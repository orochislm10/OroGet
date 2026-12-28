package main

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const version = "2.2.3"
const extensionID = "opklhgiigmdclfldjibmijlaeaonboga"

type Settings struct {
	Dir    string `json:"dir"`
	Conns  int    `json:"conns"`
	Active int    `json:"active"`
	Limit  int64  `json:"limit"` // KB/s, 0 = no limit
	Proxy  string `json:"proxy"` // "" = Windows setting, "direct" = none
	UA     string `json:"ua"`    // "" = the browser's own, a key of agents, or own text
	Lang   string `json:"lang"`  // "" = same as Windows
	Theme  string `json:"theme"` // "" = same as Windows, "light", "dark"
}

type App struct {
	mu    sync.Mutex
	tasks []*Task
	set   Settings
	token string
	key   *ecdh.PrivateKey // see lock.go
	dir   string           // data folder
	quit  chan struct{}
	sweep []string // folders that may hold unfinished files of private windows
}

var app = &App{quit: make(chan struct{})}
var limit limiter
var port = 17865

var transport = newTransport()

func newTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 pickProxy,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       30 * time.Second,
		Protocols:             func() *http.Protocols { p := new(http.Protocols); p.SetHTTP1(true); return p }(), // one real connection per part
	}
}

func pickProxy(r *http.Request) (*url.URL, error) {
	h := r.URL.Hostname()
	if ip := net.ParseIP(h); h == "localhost" || (ip != nil && (ip.IsLoopback() || ip.IsPrivate())) {
		return nil, nil
	}
	app.mu.Lock()
	p := app.set.Proxy
	app.mu.Unlock()
	if p == "" {
		p = systemProxy()
	}
	if p == "" || p == "direct" {
		return nil, nil
	}
	return url.Parse(p)
}

// ---- storage ----

func (a *App) save() { // call with a.mu held
	snap := make([]*Task, 0, len(a.tasks))
	for _, t := range a.tasks {
		if !t.private { // from a private window: never written to disk
			snap = append(snap, t.snapshot())
		} else if t.Status != "done" && !slices.Contains(a.sweep, t.Dir) { // only the folder, to clean up after a crash
			a.sweep = append(a.sweep, t.Dir)
		}
	}
	b, _ := json.MarshalIndent(struct {
		Set   Settings `json:"settings"`
		Token string   `json:"token"`
		Key   string   `json:"key"`
		Tasks []*Task  `json:"tasks"`
		Sweep []string `json:"sweep,omitempty"`
	}{a.set, a.token, base64.StdEncoding.EncodeToString(a.key.Bytes()), snap, a.sweep}, "", " ")
	f := filepath.Join(a.dir, "state.json")
	if os.WriteFile(f+".tmp", b, 0o600) == nil {
		os.Rename(f+".tmp", f)
	}
}

// pieceMap gives the fill of each part in percent, for the progress bar (at most 48 cells).
func (t *Task) pieceMap() []int64 {
	n := int64(len(t.Pieces))
	if n < 2 {
		return nil
	}
	c := min(n, 48)
	out := make([]int64, c)
	for i := range out {
		var got, all int64
		for k := int64(i) * n / c; k < int64(i+1)*n/c; k++ {
			got += atomic.LoadInt64(&t.Pieces[k])
			all += t.pieceSize(int(k))
		}
		out[i] = got * 100 / max(all, 1)
	}
	return out
}

// snapshot copies a task; the counters are changed by the download goroutines, so they are read atomically.
func (t *Task) snapshot() *Task {
	c := &Task{ID: t.ID, URL: t.URL, Page: t.Page, Name: t.Name, Dir: t.Dir, Out: t.Out, Kind: t.Kind, Variant: t.Variant, Status: t.Status, Err: t.Err, Note: t.Note,
		Size: t.Size, Added: t.Added, Referer: t.Referer, Origin: t.Origin, UA: t.UA, ETag: t.ETag, LastMod: t.LastMod, Ranges: t.Ranges, PieceLen: t.PieceLen, Auto: t.Auto}
	c.Done, c.SegDone, c.SegTotal = atomic.LoadInt64(&t.Done), atomic.LoadInt64(&t.SegDone), atomic.LoadInt64(&t.SegTotal)
	if t.Pieces != nil {
		c.Pieces = make([]int64, len(t.Pieces))
		for i := range t.Pieces {
			c.Pieces[i] = atomic.LoadInt64(&t.Pieces[i])
		}
	}
	return c
}

func (a *App) load() {
	home, _ := os.UserHomeDir()
	a.set = Settings{Dir: filepath.Join(home, "Downloads"), Conns: 8, Active: 3}
	f := filepath.Join(a.dir, "state.json")
	if b, err := os.ReadFile(f); err == nil {
		var s struct {
			Set   Settings `json:"settings"`
			Token string   `json:"token"`
			Key   string   `json:"key"`
			Tasks []*Task  `json:"tasks"`
			Sweep []string `json:"sweep"`
		}
		s.Set = a.set
		s.Set.Lang = "yue" // versions before 2.0 only spoke Cantonese
		if json.Unmarshal(b, &s) == nil {
			a.set, a.token, a.key, a.tasks = s.Set, s.Token, readKey(s.Key), s.Tasks
			a.sweep = s.Sweep
		} else {
			os.Rename(f, f+".bad")
		}
	}
	for _, t := range a.tasks {
		t.Speed, t.Conns = 0, 0
		t.jar = makeJar(nil, true)
		if t.Status == "running" || t.Status == "merging" || t.Status == "queued" {
			t.Status = "paused"
		}
	}
	a.token = randHex(24) // new at each start; the extension asks again by itself
	if a.key == nil {
		a.key = newKey()
	}
	a.sweep = slices.DeleteFunc(a.sweep, sweepPrivate)
	sweepPrivate(a.set.Dir)
	if !validLang(a.set.Lang) {
		a.set.Lang = ""
	}
	setLang(a.set.Lang)
	limit.set(a.set.Limit * 1024)
	a.save()
}

// sweepPrivate removes unfinished files of private windows, left behind if OroGet was killed. It tells whether the folder is clean.
func sweepPrivate(dir string) bool {
	w := filepath.Join(dir, ".oroget")
	fs, err := os.ReadDir(w)
	clean := err == nil || (os.IsNotExist(err) && exists(dir)) // a drive that is not there now is tried again next time
	for _, f := range fs {
		if strings.HasPrefix(f.Name(), privateID) && os.RemoveAll(filepath.Join(w, f.Name())) != nil {
			clean = false
		}
	}
	os.Remove(w) // only when empty
	return clean
}

// ---- queue ----

func (a *App) find(id string) *Task {
	for _, t := range a.tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (a *App) setStatus(t *Task, s string) {
	a.mu.Lock()
	if t.Status == "running" || t.Status == "merging" {
		t.Status = s
	}
	a.mu.Unlock()
}

func (a *App) pump() { // call with a.mu held
	n := 0
	for _, t := range a.tasks {
		if t.idle != nil {
			n++
		}
	}
	for _, t := range a.tasks {
		if n >= a.set.Active {
			return
		}
		if t.Status == "queued" && t.idle == nil {
			n++
			ctx, cancel := context.WithCancel(context.Background())
			t.cancel, t.idle, t.Status, t.Err, t.Note = cancel, make(chan struct{}), "running", "", ""
			go a.run(ctx, t, a.set.Conns)
		}
	}
}

func (a *App) run(ctx context.Context, t *Task, conns int) {
	var err error
	if t.Kind == "http" {
		err = t.runHTTP(ctx, conns)
	} else if t.Kind == "yt" {
		err = t.runYT(ctx, conns)
	} else {
		err = t.runStream(ctx, conns)
	}
	stopped := ctx.Err() != nil // read before cancel below
	a.mu.Lock()
	defer a.mu.Unlock()
	t.cancel()
	close(t.idle)
	t.idle, t.Speed = nil, 0
	switch {
	case err == nil:
		t.Status = "done"
		t.cookies, t.jar = nil, makeJar(nil, true) // logins are not needed any more
	case stopped:
		if t.Status != "queued" {
			t.Status = "paused"
		}
	default:
		t.Status, t.Err = "error", friendly(err)
	}
	a.pump()
	a.save()
}

func friendly(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return tr("連線逾時")
	}
	var fe fatalErr
	if errors.As(err, &fe) {
		return fe.s
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return tr("搵唔到伺服器：") + de.Name
	}
	return err.Error()
}

func (a *App) stop(t *Task, status string) {
	a.mu.Lock()
	idle := t.idle
	if t.Status == "running" || t.Status == "merging" || t.Status == "queued" {
		t.Status = status
	}
	if t.cancel != nil {
		t.cancel()
	}
	a.mu.Unlock()
	if idle != nil {
		<-idle
	}
}

func (a *App) ticker() {
	tk := time.NewTicker(time.Second)
	n := 0
	for range tk.C {
		n++
		a.mu.Lock()
		busy := false
		for _, t := range a.tasks {
			d := atomic.LoadInt64(&t.Done)
			if t.idle != nil {
				busy = true
				t.Speed = (t.Speed*2 + max(0, d-t.last)) / 3
			}
			t.last = d
		}
		if busy && n%3 == 0 {
			a.save()
		}
		a.mu.Unlock()
	}
}

// ---- API ----

type AddReq struct {
	URL     string   `json:"url"`
	Name    string   `json:"name"`
	Page    string   `json:"page"`
	Kind    string   `json:"kind"`
	Variant string   `json:"variant"`
	Referer string   `json:"referer"`
	Origin  string   `json:"origin"`
	UA      string   `json:"ua"`
	Cookies []Cookie `json:"cookies"`
	Capture bool     `json:"capture"` // taken over from the browser: must match what the browser saw
	Size    int64    `json:"size"`
	Mime    string   `json:"mime"`
	Private bool     `json:"private"` // from a private window
	Media   string   `json:"media"`   // "video" or "audio": offered as that, so it is saved as that
	Grab    bool     `json:"grab"`    // YouTube: the browser sends the pieces, see grab.go
	Seat    string   `json:"seat"`    // which of the site's accounts is in use: an answer for one is not reused for another
}

func oneLine(s string) string { return strings.NewReplacer("\r", "", "\n", "").Replace(s) }

func (q *AddReq) task() (*Task, error) {
	u, err := url.Parse(strings.TrimSpace(q.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fatal("連結唔啱，要 http 或者 https 開頭")
	}
	u.Fragment = ""
	if y, _ := siteURL(u.String()); y != "" {
		return &Task{ID: randHex(6), URL: y, Page: y, Name: q.Name, Variant: q.Variant, Kind: "yt", Status: "queued", Added: time.Now(), Size: -1, jar: makeJar(nil, true), cookies: q.Cookies, seat: q.Seat}, nil
	}
	if q.Kind == "yt" {
		return nil, fatal("呢個唔係 YouTube 或者 Bilibili 影片連結")
	}
	return &Task{ID: randHex(6), URL: u.String(), Page: oneLine(q.Page), Name: q.Name, Variant: q.Variant, Kind: q.Kind,
		Referer: oneLine(q.Referer), Origin: oneLine(q.Origin), UA: oneLine(q.UA), Status: "queued", Added: time.Now(), Size: -1, jar: makeJar(q.Cookies, u.Scheme == "https")}, nil
}

func isManifest(ct, u string) bool {
	m, _, _ := mime.ParseMediaType(ct)
	m = strings.ToLower(m)
	if strings.Contains(m, "mpegurl") || m == "application/dash+xml" {
		return true
	}
	p, _ := url.Parse(u)
	e := strings.ToLower(path.Ext(p.Path))
	return (e == ".m3u8" || e == ".mpd") && !strings.HasPrefix(m, "video/") && m != "text/html"
}

const privateID = "private-"

// A site can start a download without a press. The browser asks before it keeps a program and checks it; OroGet cannot, so it leaves those alone.
func errProgram() error { return fatal("程式檔留返畀瀏覽器檢查同下載") }

func (a *App) add(ctx context.Context, q *AddReq) (*Task, error) {
	t, err := q.task()
	if err != nil {
		return nil, err
	}
	if q.Private {
		t.private, t.ID = true, privateID+t.ID
	}
	t.Auto = q.Capture
	if q.Capture && program(cleanName(q.Name)) {
		return nil, errProgram()
	}
	if t.Kind == "yt" {
		if q.Grab {
			if !ytID.MatchString(strings.TrimPrefix(t.URL, "https://www.youtube.com/watch?v=")) {
				return nil, fatal("呢個唔係 YouTube 或者 Bilibili 影片連結")
			}
			t.grab, t.Size = newGrab(), max(q.Size, -1)
		}
		var j struct {
			Thumb string `json:"thumbnail"`
		}
		json.Unmarshal(t.cached(), &j)
		if !t.private { // the picture is kept on disk for a moment
			t.cover = coverLink(t.URL, j.Thumb)
		}
		if t.Name == "" {
			t.Name = tr("影片.mp4")
		}
	} else if t.Kind != "hls" && t.Kind != "dash" {
		p, err := t.probe(ctx)
		if err != nil {
			return nil, err
		}
		t.Kind, t.Size = "http", p.Size
		if q.Capture {
			got, _, _ := mime.ParseMediaType(p.CT)
			want, _, _ := mime.ParseMediaType(q.Mime)
			if (got == "text/html" && want != "text/html") || (q.Size > 0 && p.Size > 0 && q.Size != p.Size) {
				return nil, fatal("同瀏覽器見到嘅檔案唔同，留返畀瀏覽器下載")
			}
			if free := freeSpace(a.folder()); free >= 0 && p.Size > free-5*spare {
				return nil, fatal("磁碟空間不足")
			}
		} else if isManifest(p.CT, t.URL) {
			t.Kind = "hls"
		}
		if t.Name == "" {
			t.Name = p.Name
		}
		if t.Kind == "http" {
			t.Name = withExt(cleanName(t.Name), p.CT, q.Media)
			if q.Capture && program(t.Name) {
				return nil, errProgram()
			}
		}
	}
	if t.Name == "" {
		u, _ := url.Parse(t.URL)
		t.Name = path.Base(u.Path)
	}
	t.Name = cleanName(t.Name)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range a.tasks { // a double click must not start the same download twice
		if x.URL == t.URL && x.Variant == t.Variant && x.private == t.private && (x.Status == "running" || x.Status == "queued") {
			return x, nil
		}
	}
	t.Dir = a.set.Dir
	if err := os.MkdirAll(t.Dir, 0o755); err != nil {
		return nil, fatal("下載資料夾用唔到：%v", err)
	}
	a.tasks = append(a.tasks, t)
	a.pump()
	a.save()
	return t, nil
}

func (a *App) folder() string { a.mu.Lock(); defer a.mu.Unlock(); return a.set.Dir }

// act does what a button on a download asks for.
func (a *App) act(id, do string) error {
	if do == "clear" {
		a.mu.Lock()
		keep := []*Task{}
		for _, t := range a.tasks {
			if t.Status != "done" {
				keep = append(keep, t)
			}
		}
		a.tasks = keep
		a.save()
		a.mu.Unlock()
		return nil
	}
	a.mu.Lock()
	t := a.find(id)
	a.mu.Unlock()
	if t == nil {
		return fatal("搵唔到呢個項目")
	}
	switch do {
	case "pause":
		a.stop(t, "paused")
	case "resume":
		a.mu.Lock()
		if t.idle == nil && (t.Status == "paused" || t.Status == "error") {
			t.Status, t.Err = "queued", ""
			a.pump()
		}
		a.mu.Unlock()
	case "remove": // takes it off the list; a finished file stays on disk
		a.stop(t, "paused")
		a.mu.Lock()
		for i, x := range a.tasks {
			if x == t {
				a.tasks = append(a.tasks[:i:i], a.tasks[i+1:]...)
				break
			}
		}
		a.mu.Unlock()
		if t.Status != "done" {
			os.RemoveAll(t.work())
			os.Remove(filepath.Join(t.Dir, ".oroget"))
		}
	case "open", "show":
		if t.Status != "done" || !exists(t.Out) {
			return fatal("檔案唔喺度")
		}
		if do == "open" {
			if program(t.Out) && !marked(t.Out) {
				if markWeb(t.Out); !marked(t.Out) { // for example a USB stick: Windows would start it without its warning
					showFile(t.Out)
					return fatal("呢隻碟記唔到「來自互聯網」標記，Windows 唔會警告。請喺資料夾自己開")
				}
			}
			openFile(t.Out)
		} else {
			showFile(t.Out)
		}
	default:
		return fatal("唔識呢個動作")
	}
	a.mu.Lock()
	a.save()
	a.mu.Unlock()
	return nil
}

// change checks and applies new settings.
func (a *App) change(s Settings, auto *bool) (Settings, error) {
	s.Dir = strings.TrimSpace(s.Dir)
	if !filepath.IsAbs(s.Dir) {
		return s, fatal("資料夾要寫完整路徑，例如 D:\\下載")
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return s, fatal("資料夾用唔到：%v", err)
	}
	s.Conns, s.Active, s.Limit = min(max(s.Conns, 1), 32), min(max(s.Active, 1), 10), max(s.Limit, 0)
	s.Proxy = strings.TrimSpace(s.Proxy)
	var err error
	if s.UA, err = checkAgent(s.UA); err != nil {
		return s, err
	}
	if !validLang(s.Lang) {
		s.Lang = ""
	}
	if s.Theme != "light" && s.Theme != "dark" {
		s.Theme = ""
	}
	if s.Proxy != "" && s.Proxy != "direct" {
		if u, err := url.Parse(s.Proxy); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5") {
			return s, fatal("代理格式：http://127.0.0.1:7890 或者 socks5://127.0.0.1:7890")
		}
	}
	if auto != nil && *auto != autostart() {
		if err := setAutostart(*auto); err != nil {
			return s, err
		}
	}
	a.mu.Lock()
	a.set = s
	setLang(s.Lang)
	limit.set(s.Limit * 1024)
	a.pump()
	a.save()
	a.mu.Unlock()
	transport.CloseIdleConnections()
	outside.CloseIdleConnections()
	return s, nil
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		w.WriteHeader(400)
		v = map[string]string{"error": friendly(err)}
	}
	json.NewEncoder(w).Encode(v)
}

// sealed locks the one answer that reply writes.
type sealed struct {
	http.ResponseWriter
	l      *lock
	status int
}

func (s *sealed) WriteHeader(c int) { s.status = c }
func (s *sealed) Write(b []byte) (int, error) {
	s.Header().Set("Content-Type", "application/octet-stream")
	s.ResponseWriter.WriteHeader(s.status)
	_, err := s.ResponseWriter.Write(s.l.seal(s.status, b))
	return len(b), err
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	api := func(p string, f func(r *http.Request, body []byte) (any, error)) {
		mux.HandleFunc("POST /api/"+p, func(w http.ResponseWriter, r *http.Request) {
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
			if err != nil {
				http.Error(w, "body", 400)
				return
			}
			token, out := r.Header.Get("X-OroGet-Token"), w
			if k := r.Header.Get("X-OroGet-Key"); k != "" { // the extension since 2.0.5; older ones and OroGet itself use the token alone
				l, err := openLock(a.key, k, p)
				if err == nil {
					token, b, err = l.open(b)
				}
				if err != nil {
					http.Error(w, "lock", 401)
					return
				}
				out = &sealed{ResponseWriter: w, l: l, status: 200}
			}
			if subtle.ConstantTimeCompare([]byte(token), []byte(a.token)) != 1 {
				http.Error(w, "token", 401)
				return
			}
			v, err := f(r, b)
			reply(out, v, err)
		})
	}
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "oroget "+version) })
	mux.HandleFunc("POST /pair", func(w http.ResponseWriter, r *http.Request) {
		// web pages cannot fake the Origin header, so only our own extension gets the token
		if r.Header.Get("Origin") != "chrome-extension://"+extensionID {
			http.Error(w, "no", 403)
			return
		}
		q := r.URL.Query()
		log.Printf("browser: extension %.12q access=%.2q button=%.2q", q.Get("v"), q.Get("access"), q.Get("button"))
		reply(w, map[string]string{"token": a.token, "key": base64.StdEncoding.EncodeToString(a.key.PublicKey().Bytes()), "version": version, "lang": lang()}, nil)
	})
	api("list", func(*http.Request, []byte) (any, error) {
		auto := autostart()
		a.mu.Lock()
		defer a.mu.Unlock()
		out := []map[string]any{}
		for _, t := range a.tasks {
			h := ""
			if u, e := url.Parse(t.URL); e == nil {
				h = u.Host
			}
			out = append(out, map[string]any{"id": t.ID, "name": t.Name, "host": h, "kind": t.Kind, "status": t.Status, "err": t.Err, "note": t.Note, "size": t.Size,
				"done": atomic.LoadInt64(&t.Done), "segDone": atomic.LoadInt64(&t.SegDone), "segTotal": atomic.LoadInt64(&t.SegTotal), "speed": t.Speed,
				"conns": atomic.LoadInt32(&t.Conns), "added": t.Added.UnixMilli(), "out": t.Out, "missing": t.Status == "done" && !exists(t.Out), "map": t.pieceMap()})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i]["added"].(int64) > out[j]["added"].(int64) })
		return map[string]any{"tasks": out, "settings": a.set, "ffmpeg": ffmpegPath() != "", "autostart": auto, "lang": lang(), "version": version}, nil
	})
	api("add", func(r *http.Request, b []byte) (any, error) {
		var q AddReq
		if err := json.Unmarshal(b, &q); err != nil {
			return nil, err
		}
		c, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		t, err := a.add(c, &q)
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": t.ID, "name": t.Name}, nil
	})
	api("inspect", func(r *http.Request, b []byte) (any, error) {
		var q AddReq
		if err := json.Unmarshal(b, &q); err != nil {
			return nil, err
		}
		t, err := q.task()
		if err != nil {
			return nil, err
		}
		wait := 15 * time.Second
		if t.Kind == "yt" {
			wait = 60 * time.Second
		}
		c, cancel := context.WithTimeout(r.Context(), wait)
		defer cancel()
		if t.Kind == "yt" {
			j, vs, err := t.ytInspect(c)
			if err != nil {
				return nil, err
			}
			return map[string]any{"kind": t.Kind, "variants": vs, "title": j.Title, "duration": j.Dur, "cover": coverLink(t.URL, j.Thumb)}, nil
		}
		vs, err := t.inspect(c)
		if err != nil {
			return nil, err
		}
		for i := range vs {
			vs[i].Group = "video"
		}
		return map[string]any{"kind": t.Kind, "variants": vs}, nil
	})
	api("piece", func(_ *http.Request, b []byte) (any, error) {
		var p Piece
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		return a.piece(&p)
	})
	api("act", func(_ *http.Request, b []byte) (any, error) {
		var q struct{ ID, Do string }
		if err := json.Unmarshal(b, &q); err != nil {
			return nil, err
		}
		if q.Do == "open" || q.Do == "show" { // only a person at the window opens files
			return nil, fatal("唔識呢個動作")
		}
		return "ok", a.act(q.ID, q.Do)
	})
	api("settings", func(_ *http.Request, b []byte) (any, error) {
		a.mu.Lock()
		in := struct {
			Settings
			Auto *bool `json:"autostart"`
		}{Settings: a.set}
		a.mu.Unlock()
		if err := json.Unmarshal(b, &in); err != nil {
			return nil, err
		}
		a.mu.Lock()
		same := in.Dir == a.set.Dir
		a.mu.Unlock()
		if !same {
			return nil, fatal("儲存位置只可以喺 OroGet 視窗改")
		}
		return a.change(in.Settings, in.Auto)
	})
	api("ytupdate", func(r *http.Request, _ []byte) (any, error) {
		c, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()
		v, err := ytUpdate(c)
		return map[string]string{"version": v}, err
	})
	// why a video page has or has not got its button: a word, never an address
	api("note", func(_ *http.Request, b []byte) (any, error) {
		var q struct {
			Why, V string
			Hidden bool
			W, H   int
		}
		if err := json.Unmarshal(b, &q); err != nil {
			return nil, err
		}
		if notes.Add(1) < 2000 { // the log stays small
			log.Printf("button: %.160q extension %.12q hidden=%v page=%dx%d", q.Why, q.V, q.Hidden, q.W, q.H)
		}
		return "ok", nil
	})
	api("window", func(*http.Request, []byte) (any, error) { showWindow(); return "ok", nil })
	api("quit", func(*http.Request, []byte) (any, error) {
		go func() { time.Sleep(300 * time.Millisecond); close(a.quit) }()
		return "ok", nil
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != fmt.Sprintf("127.0.0.1:%d", port) { // stops DNS rebinding
			http.Error(w, "host", 403)
			return
		}
		// web pages get no answer at all, so they cannot tell that OroGet is here
		if o, s := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site"); o != "chrome-extension://"+extensionID && (o != "" || (s != "" && s != "none")) {
			panic(http.ErrAbortHandler)
		}
		if ok, _ := r.Context().Value(ownUser{}).(bool); !ok {
			if strangers.Add(1) < 50 {
				log.Print("refused: a program of another Windows user, or one that cannot be identified")
			}
			http.Error(w, "user", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func home() string { return fmt.Sprintf("http://127.0.0.1:%d/", port) }

var notes, strangers atomic.Int32

type ownUser struct{}

// server notes for each connection whether the program at the other end belongs to the same Windows user.
func (a *App) server() *http.Server {
	return &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second, ConnContext: func(ctx context.Context, c net.Conn) context.Context {
		return context.WithValue(ctx, ownUser{}, sameUser(c.RemoteAddr(), c.LocalAddr()))
	}}
}

// olderRunning tells whether the port is held by an OroGet of another version, which should make way.
func olderRunning() bool {
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	r, err := c.Get(home() + "ping")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 200))
	v, ok := strings.CutPrefix(strings.Trim(strings.TrimSpace(string(b)), `"`), "oroget ")
	return ok && v != version
}

// dialOwn connects only to a program of the same Windows user, so nobody else on the PC gets to see the token.
func dialOwn(ctx context.Context, network, addr string) (net.Conn, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	if !sameUser(c.RemoteAddr(), c.LocalAddr()) {
		c.Close()
		return nil, errors.New("another user has the port")
	}
	return c, nil
}

// quitRequest is locked, so only the real OroGet can read it. Versions before 2.0.5 have no key and need the token itself.
func quitRequest(token string, k *ecdh.PrivateKey) *http.Request {
	if k != nil {
		pub := base64.StdEncoding.EncodeToString(newKey().PublicKey().Bytes())
		if l, err := openLock(k, pub, "quit"); err == nil {
			r, _ := http.NewRequest("POST", home()+"api/quit", bytes.NewReader(l.ask(token, []byte("{}"), time.Now())))
			r.Header.Set("X-OroGet-Key", pub)
			return r
		}
	}
	r, _ := http.NewRequest("POST", home()+"api/quit", strings.NewReader("{}"))
	r.Header.Set("X-OroGet-Token", token)
	return r
}

// takeOver asks an older OroGet on the port to stop, so a new version can start by itself.
func takeOver() net.Listener {
	b, err := os.ReadFile(filepath.Join(app.dir, "state.json"))
	var s struct{ Token, Key string }
	if err != nil || json.Unmarshal(b, &s) != nil {
		return nil
	}
	c := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: dialOwn}}
	r := quitRequest(s.Token, readKey(s.Key))
	if resp, err := c.Do(r); err != nil {
		return nil
	} else if resp.Body.Close(); resp.StatusCode != 200 {
		return nil
	}
	for i := 0; i < 50; i++ {
		time.Sleep(200 * time.Millisecond)
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			return ln
		}
	}
	return nil
}

func shutdown() {
	app.mu.Lock()
	ts := append([]*Task{}, app.tasks...)
	app.mu.Unlock()
	for _, t := range ts {
		app.stop(t, "paused")
		if t.private { // it will not be in the list next time
			os.RemoveAll(t.work())
			os.Remove(filepath.Join(t.Dir, ".oroget"))
		}
	}
	app.mu.Lock()
	app.save()
	app.mu.Unlock()
}

func main() {
	bg := flag.Bool("background", false, "start without showing the window")
	data := flag.String("data", "", "data folder")
	flag.IntVar(&port, "port", port, "port (the extension expects the default)")
	flag.Parse()
	cfg, _ := os.UserConfigDir()
	app.dir = filepath.Join(cfg, "OroGet")
	if *data != "" {
		app.dir = *data
	}
	os.MkdirAll(app.dir, 0o700)
	setLang("")
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		if !olderRunning() && showExisting(!*bg) {
			return
		}
		if ln = takeOver(); ln == nil {
			fail(fmt.Sprintf(tr("另一個程式用咗 OroGet 嘅埠（%d），開唔到。"), port))
			return
		}
	}
	if f, err := os.Create(filepath.Join(app.dir, "log.txt")); err == nil {
		log.SetOutput(f)
	}
	if f, err := os.OpenFile(filepath.Join(app.dir, "crash.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{}) // the reason, if the app ever stops by itself
		f.Close()
	}
	sweepCookies()
	app.load()
	go app.ticker()
	srv := app.server()
	go func() { log.Println(srv.Serve(ln)) }()
	runWindow(!*bg)
	shutdown()
}
