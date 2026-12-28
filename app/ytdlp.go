package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Video pages that cannot be sniffed go through yt-dlp (with Deno for YouTube's own script), kept next to OroGet.exe.

var ytID = regexp.MustCompile(`^[\w-]{11}$`)
var biliID = regexp.MustCompile(`^(BV[0-9A-Za-z]{10}|av\d{1,16})$`)
var biliEp = regexp.MustCompile(`^(ep|ss)\d{1,12}$`)
var biliShort = regexp.MustCompile(`^[0-9A-Za-z]{4,16}$`)

// siteURL returns the clean address and the site ("youtube", "bilibili"), or "" for any other link.
var biliLang = regexp.MustCompile(`^[a-z]{2}(-[A-Za-z]{2,4})?$`)

func siteURL(raw string) (string, string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ""
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	id := ""
	switch strings.ToLower(u.Hostname()) {
	case "youtu.be":
		id = p[0]
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		if p[0] == "watch" {
			id = u.Query().Get("v")
		} else if len(p) > 1 && (p[0] == "shorts" || p[0] == "live" || p[0] == "embed") {
			id = p[1]
		}
	case "bilibili.com", "www.bilibili.com", "m.bilibili.com":
		if len(p) > 1 && biliLang.MatchString(p[0]) { // /zh-Hans/video/...
			p = p[1:]
		}
		if b := u.Query().Get("bvid"); biliID.MatchString(b) && p[0] != "video" { // watch later, lists, festivals
			return "https://www.bilibili.com/video/" + b + "?p=1", "bilibili"
		}
		if len(p) > 1 && p[0] == "video" && biliID.MatchString(p[1]) {
			n, _ := strconv.Atoi(u.Query().Get("p"))
			return fmt.Sprintf("https://www.bilibili.com/video/%s?p=%d", p[1], min(max(n, 1), 9999)), "bilibili"
		}
		if len(p) > 2 && p[0] == "bangumi" && p[1] == "play" && biliEp.MatchString(p[2]) {
			return "https://www.bilibili.com/bangumi/play/" + p[2], "bilibili"
		}
	case "b23.tv":
		if len(p) == 1 && biliShort.MatchString(p[0]) {
			return "https://b23.tv/" + p[0], "bilibili"
		}
	}
	if ytID.MatchString(id) {
		return "https://www.youtube.com/watch?v=" + id, "youtube"
	}
	return "", ""
}

func tool(name string) string {
	exe, _ := os.Executable()
	p := filepath.Join(filepath.Dir(exe), name+filepath.Ext(ffmpegName()))
	if exists(p) {
		return p
	}
	return ""
}

func ytProxy() []string {
	app.mu.Lock()
	p := app.set.Proxy
	app.mu.Unlock()
	switch p {
	case "":
		return nil // yt-dlp follows the Windows setting by itself
	case "direct":
		return []string{"--proxy", ""}
	}
	return []string{"--proxy", p}
}

// ytCommand prepares yt-dlp. The cookie file only exists while it runs; call done afterwards.
func (t *Task) ytCommand(ctx context.Context, args ...string) (*exec.Cmd, func(), error) {
	bin, deno := tool("yt-dlp"), tool("deno")
	if bin == "" || deno == "" {
		return nil, nil, fatal("搵唔到 yt-dlp.exe 或者 deno.exe，要放喺 OroGet.exe 隔籬")
	}
	target := []string{"--", t.URL}
	if info := filepath.Join(t.work(), "info.json"); len(args) > 0 && args[0] == useInfo {
		args, target = args[1:], []string{"--load-info-json", info}
	}
	a := []string{"--ignore-config", "--no-playlist", "--encoding", "utf-8", "--js-runtimes", "deno:" + deno, "--cache-dir", filepath.Join(app.dir, "yt-cache")}
	a = append(a, ytProxy()...)
	if ff := ffmpegPath(); ff != "" {
		a = append(a, "--ffmpeg-location", ff)
	}
	done := func() {}
	if len(t.cookies) > 0 {
		var b strings.Builder
		b.WriteString("# Netscape HTTP Cookie File\n")
		for _, c := range t.cookies {
			if strings.ContainsAny(c.Name+c.Value+c.Domain+c.Path, "\t\r\n") {
				continue
			}
			tf := func(x bool) string { return strings.ToUpper(strconv.FormatBool(x)) }
			dom := c.Domain
			if !c.HostOnly && !strings.HasPrefix(dom, ".") {
				dom = "." + dom
			}
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%d\t%s\t%s\n", dom, tf(!c.HostOnly), c.Path, tf(c.Secure), time.Now().Add(24*time.Hour).Unix(), c.Name, c.Value)
		}
		f := filepath.Join(app.dir, "yt-"+randHex(8)+".cookies")
		if err := os.WriteFile(f, []byte(b.String()), 0o600); err != nil {
			return nil, nil, fatal("寫唔到臨時檔：%v", err)
		}
		done = func() { os.Remove(f) }
		a = append(a, "--cookies", f)
	}
	c := hidden(exec.CommandContext(ctx, bin, append(append(a, args...), target...)...))
	c.Cancel = func() error { return killTree(c) }
	c.WaitDelay = 5 * time.Second
	return c, done, nil
}

// sweepCookies removes files left behind if OroGet was killed.
func sweepCookies() {
	fs, _ := os.ReadDir(app.dir)
	for _, f := range fs {
		if n := f.Name(); strings.HasPrefix(n, "yt-") && strings.HasSuffix(n, ".cookies") {
			os.Remove(filepath.Join(app.dir, n))
		}
	}
}

const useInfo = "\x00info"

// A lookup is kept for a while, so choosing a quality does not ask the site a second time. Memory only.
var looked = struct {
	sync.Mutex
	m map[string]lookup
}{m: map[string]lookup{}}

type lookup struct {
	at   time.Time
	info []byte
}

func (t *Task) lookKey() string { return fmt.Sprintf("%t %q %s", len(t.cookies) > 0, t.seat, t.URL) }

func (t *Task) cached() []byte {
	looked.Lock()
	defer looked.Unlock()
	for k, l := range looked.m {
		if time.Since(l.at) > 30*time.Minute {
			delete(looked.m, k)
		}
	}
	return looked.m[t.lookKey()].info
}

func (t *Task) remember(b []byte) {
	looked.Lock()
	defer looked.Unlock()
	delete(looked.m, t.lookKey())
	if b != nil {
		if len(looked.m) >= 8 {
			clear(looked.m)
		}
		looked.m[t.lookKey()] = lookup{time.Now(), b}
	}
}

func ytError(s string) error {
	last := ""
	for _, l := range strings.Split(s, "\n") {
		if x, ok := strings.CutPrefix(strings.TrimSpace(l), "ERROR: "); ok {
			last = x
		}
	}
	has := func(x string) bool { return strings.Contains(strings.ToLower(last), x) }
	switch {
	case has("not a bot"), has("sign in to confirm your age"), has("login required"):
		return fatal("網站唔畀直接攞。喺瀏覽器播住條片幾秒，再撳影片上面嘅下載掣")
	case has("412"), has("352"):
		return fatal("Bilibili 暫時擋住呢個網絡，過一陣再試或者轉條節點")
	case has("premium"), has("大会员"), has("vip"):
		return fatal("呢條片要大會員先睇到")
	case has("private video"):
		return fatal("呢條係私人影片")
	case has("drm"):
		return fatal(drmMsg)
	case has("unavailable"), has("not available"), has("deleted"), has("geo"):
		return fatal("呢條片睇唔到（可能有地區限制或者已經刪除）")
	case has("403"), has("requested format"), has("nsig"), has("challenge"):
		return fatal("網站可能改咗嘢。去設定撳「更新」再試")
	case last == "":
		return fatal("yt-dlp 出錯，冇講原因")
	}
	r := []rune(last)
	return fatal("網站回覆：%s", string(r[:min(len(r), 180)]))
}

type ytInfo struct {
	Type    string  `json:"_type"`
	Title   string  `json:"title"`
	Dur     float64 `json:"duration"`
	Live    string  `json:"live_status"`
	Thumb   string  `json:"thumbnail"`
	Formats []struct {
		W    int     `json:"width"`
		H    int     `json:"height"`
		V    string  `json:"vcodec"`
		A    string  `json:"acodec"`
		Ch   int     `json:"audio_channels"`
		Note string  `json:"format_note"`
		Size float64 `json:"filesize"`
		Appr float64 `json:"filesize_approx"`
	} `json:"formats"`
}

var noteRes = regexp.MustCompile(`^(\d{3,4})p`)

// resName turns 1072 into 1080p: sites often crop a few lines.
func resName(h int, note string) string {
	if m := noteRes.FindStringSubmatch(note); m != nil {
		return m[1] + "p"
	}
	for _, s := range []int{144, 240, 360, 480, 720, 1080, 1440, 2160, 4320} {
		if d := h - s; d*20 <= s && d*20 >= -s {
			return fmt.Sprintf("%dp", s)
		}
	}
	return fmt.Sprintf("%dp", h)
}

func (t *Task) ytInspect(ctx context.Context) (*ytInfo, []Variant, error) {
	out := t.cached()
	if out == nil {
		c, done, err := t.ytCommand(ctx, "--no-warnings", "-J")
		if err != nil {
			return nil, nil, err
		}
		defer done()
		var eb bytes.Buffer
		c.Stderr = &eb
		out, err = c.Output()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if err != nil {
			return nil, nil, ytError(eb.String())
		}
	}
	j := &ytInfo{}
	if err := json.Unmarshal(out, j); err != nil {
		return nil, nil, fatal("讀唔到影片資料")
	}
	if j.Type == "playlist" {
		return nil, nil, fatal("呢個係合集，請開返其中一集再試")
	}
	if j.Live == "is_live" || j.Live == "is_upcoming" {
		return nil, nil, fatal("呢個係直播，暫時唔支援")
	}
	type pick struct {
		id, rank int
		size     int64
	}
	best, audio, stereo, sound := map[string]pick{}, int64(0), int64(0), false
	for _, f := range j.Formats {
		size := int64(max(f.Size, f.Appr))
		if f.V == "none" || f.V == "" {
			if f.A != "" && f.A != "none" {
				sound = true
				if strings.HasPrefix(f.A, "mp4a") {
					audio = max(audio, size)
					if f.Ch <= 2 { // what a video is joined with
						stereo = max(stereo, size)
					}
				}
			}
			continue
		}
		h := f.H // the short side, which is also how yt-dlp counts
		if f.W > 0 {
			h = min(f.W, f.H)
		}
		if h < 100 || strings.HasPrefix(f.V, "images") {
			continue
		}
		sound = sound || (f.A != "" && f.A != "none")
		p := pick{h, 0, size}
		if strings.HasPrefix(f.V, "avc") { // the download prefers this one, it plays everywhere
			p.rank = 2
		}
		if f.A == "none" || f.A == "" { // separate picture and sound beat an old ready-mixed file
			p.rank++
		}
		n := resName(h, f.Note)
		if o, ok := best[n]; !ok || p.id > o.id || (p.id == o.id && (p.rank > o.rank || (p.rank == o.rank && p.size > o.size))) {
			best[n] = p
		}
	}
	var vs []Variant
	for n, p := range best {
		v := Variant{ID: fmt.Sprintf("yt:%d", p.id), Label: n, BW: int64(p.id), Group: "video"}
		if p.size > 0 {
			v.Size = p.size + stereo
		}
		vs = append(vs, v)
	}
	if len(vs) == 0 && !sound {
		return nil, nil, fatal("網站冇畀到可以下載嘅影片")
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].BW > vs[j].BW })
	vs = vs[:min(len(vs), 8)]
	if sound {
		vs = append(vs, Variant{ID: "yt:audio", Label: "M4A", Group: "audio", Size: audio}, Variant{ID: "yt:mp3", Label: "MP3", Group: "audio"})
	}
	t.remember(out)
	return j, vs, nil
}

func (t *Task) runYT(ctx context.Context, conns int) error {
	if err := os.MkdirAll(t.work(), 0o755); err != nil {
		return fatal("開唔到資料夾：%v", err)
	}
	if t.grab != nil {
		return t.runGrab(ctx)
	}
	args := []string{"--no-warnings", "--no-simulate", "--progress", "--newline", "--no-mtime", "-N", strconv.Itoa(min(conns, 8)), "-o", "out.%(ext)s",
		"--print", "before_dl:OG-T|%(title)s", "--print", "before_dl:OG-S|%(filesize,filesize_approx)s",
		"--progress-template", "download:OG-D|%(progress.downloaded_bytes)s|%(info.format_id)s", "--progress-template", "postprocess:OG-P|%(progress.status)s"}
	if t.Variant == "yt:audio" || t.Variant == "yt:mp3" {
		args = append(args, "-f", "ba[ext=m4a]/ba")
	} else {
		s := "vcodec:h264,acodec:aac"
		if h, err := strconv.Atoi(strings.TrimPrefix(t.Variant, "yt:")); err == nil {
			s = fmt.Sprintf("res:%d,%s", h, s)
		} else {
			s = "res:1080," + s
		}
		args = append(args, "-f", "bv*+ba/b", "-S", s, "--merge-output-format", "mp4/mkv")
	}
	app.mu.Lock()
	if app.set.Limit > 0 {
		args = append(args, "-r", fmt.Sprintf("%dK", app.set.Limit))
	}
	app.mu.Unlock()
	infoFile := filepath.Join(t.work(), "info.json")
	defer os.Remove(infoFile) // it can hold the login
	var err error
	if b := t.cached(); b != nil && os.WriteFile(infoFile, b, 0o600) == nil {
		err = t.ytDownload(ctx, append([]string{useInfo}, args...))
		os.Remove(infoFile)
		if err != nil && ctx.Err() == nil { // the addresses in it may have expired: ask the site again
			t.remember(nil)
			err = t.ytDownload(ctx, args)
		}
	} else {
		err = t.ytDownload(ctx, args)
	}
	if err != nil {
		return err
	}
	fs, _ := os.ReadDir(t.work())
	for _, f := range fs {
		if e := filepath.Ext(f.Name()); f.Name() == "out"+e && e != ".part" {
			src := filepath.Join(t.work(), f.Name())
			if t.Variant == "yt:mp3" {
				app.setStatus(t, "merging")
				ff, mp3 := ffmpegPath(), filepath.Join(t.work(), "sound.mp3")
				if ff == "" {
					return fatal("搵唔到 ffmpeg.exe，轉唔到 MP3")
				}
				if b, err := hidden(exec.CommandContext(ctx, ff, "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-i", src, "-vn", "-c:a", "libmp3lame", "-q:a", "0", mp3)).CombinedOutput(); err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					return fatal("轉 MP3 失敗：%s", strings.ToValidUTF8(string(b[:min(len(b), 150)]), ""))
				}
				src, e = mp3, ".mp3"
			}
			if err := t.checkMedia(ctx, src, !strings.HasPrefix(t.Variant, "yt:a") && t.Variant != "yt:mp3"); err != nil {
				return err
			}
			return t.finish(src, strings.TrimSuffix(t.Name, ".mp4")+e)
		}
	}
	return fatal("yt-dlp 完成咗，但係搵唔到檔案")
}

// ytDownload runs yt-dlp once and follows its progress.
func (t *Task) ytDownload(ctx context.Context, args []string) error {
	c, done, err := t.ytCommand(ctx, args...)
	if err != nil {
		return err
	}
	defer done()
	c.Dir = t.work()
	var eb bytes.Buffer
	c.Stderr = &eb
	pipe, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return fatal("開唔到 yt-dlp：%v", err)
	}
	atomic.StoreInt64(&t.Done, 0)
	var before, now int64 // finished tracks, current track
	track := ""
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		p := strings.SplitN(strings.TrimSpace(sc.Text()), "|", 3)
		switch {
		case p[0] == "OG-T" && len(p) > 1:
			app.locked(func() { t.Name = cleanName(strings.Join(p[1:], "|") + ".mp4") })
		case p[0] == "OG-S" && len(p) > 1:
			if n, e := strconv.ParseFloat(p[1], 64); e == nil {
				app.locked(func() { t.Size = int64(n) })
			}
		case p[0] == "OG-D" && len(p) == 3:
			if p[2] != track {
				before, now, track = before+now, 0, p[2]
			}
			if n, e := strconv.ParseFloat(p[1], 64); e == nil {
				now = int64(n)
			}
			atomic.StoreInt64(&t.Done, before+now)
		case p[0] == "OG-P":
			app.setStatus(t, "merging")
		}
	}
	err = c.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return ytError(eb.String())
	}
	return nil
}

var streamRe = regexp.MustCompile(`Stream #\d+:\d+.*?: (Video|Audio): ([^\n]*)`)
var sizeRe = regexp.MustCompile(`\b(\d{2,5})x(\d{2,5})\b`)

// checkMedia opens the finished file and decodes its first seconds, so a file without picture or sound is noticed.
func (t *Task) checkMedia(ctx context.Context, p string, wantVideo bool) error {
	ff := ffmpegPath()
	if ff == "" {
		return nil
	}
	look := func(how ...string) ([]byte, error) {
		a := append([]string{"-hide_banner", "-nostdin", "-xerror", "-t", "5", "-i", p, "-map", "0:v:0?", "-map", "0:a:0?"}, how...)
		return hidden(exec.CommandContext(ctx, ff, append(a, "-f", "null", "-")...)).CombinedOutput()
	}
	b, err := look()
	if err != nil && bytes.Contains(b, []byte("Video: av1")) { // our small ffmpeg cannot decode AV1: read the picture data without decoding
		b, err = look("-c:v", "copy")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	in, _, _ := strings.Cut(string(b), "Stream mapping:")
	video, audio := "", false
	for _, m := range streamRe.FindAllStringSubmatch(in, -1) {
		if m[1] == "Audio" {
			audio = true
		} else if x := sizeRe.FindStringSubmatch(m[2]); x != nil && video == "" {
			video = x[1] + "×" + x[2]
		}
	}
	var note string
	switch {
	case err != nil:
		note = tr("檢查時有錯，請播放睇下")
	case wantVideo && video == "":
		return fatal("落到嘅檔案冇畫面，請再試或者揀第二個畫質")
	case !wantVideo && !audio:
		return fatal("落到嘅檔案冇聲，請再試")
	case video != "" && audio:
		note = video + tr(" · 有畫面有聲")
	case video != "":
		note = video + tr(" · 呢條片冇聲")
	default:
		note = tr("有聲")
	}
	app.locked(func() { t.Note = note })
	return nil
}

// ytUpdate lets yt-dlp fetch its own official release; it checks the file's hash itself.
func ytUpdate(ctx context.Context) (string, error) {
	bin := tool("yt-dlp")
	if bin == "" {
		return "", fatal("搵唔到 yt-dlp.exe")
	}
	app.mu.Lock()
	for _, t := range app.tasks {
		if t.Kind == "yt" && t.idle != nil {
			app.mu.Unlock()
			return "", fatal("等影片下載完先更新")
		}
	}
	app.mu.Unlock()
	c := hidden(exec.CommandContext(ctx, bin, append([]string{"--ignore-config", "--encoding", "utf-8", "-U"}, ytProxy()...)...))
	c.Cancel = func() error { return killTree(c) }
	c.WaitDelay = 5 * time.Second
	if b, err := c.CombinedOutput(); err != nil {
		return "", ytError(string(b))
	}
	v, _ := hidden(exec.CommandContext(ctx, bin, "--ignore-config", "--version")).Output()
	return strings.TrimSpace(string(v)), nil
}

// chooseFrom looks up the qualities of one link for the window.
func chooseFrom(u string) (*choice, error) {
	q := &AddReq{URL: u}
	t, err := q.task()
	if err != nil {
		return nil, err
	}
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	k := &choice{url: t.URL}
	if t.Kind == "yt" {
		j, vs, err := t.ytInspect(c)
		if err != nil {
			return nil, err
		}
		k.vs, k.title, k.cover = vs, j.Title, coverLink(t.URL, j.Thumb)
		if j.Dur > 0 {
			k.sub = clockText(j.Dur)
		}
	} else {
		if k.vs, err = t.inspect(c); err != nil {
			return nil, err
		}
		for i := range k.vs {
			k.vs[i].Group = "video"
		}
		p, _ := url.Parse(t.URL)
		k.title = filepath.Base(p.Path)
	}
	k.kind = t.Kind
	return k, nil
}

type choice struct {
	url, title, sub, kind, cover string
	vs                           []Variant
}

// coverLink gives the address of a small cover picture; only the sites' own picture servers are used.
func coverLink(page, thumb string) string {
	p, err := url.Parse(page)
	if err != nil {
		return ""
	}
	if strings.HasSuffix(p.Host, "youtube.com") {
		return "https://i.ytimg.com/vi/" + p.Query().Get("v") + "/mqdefault.jpg"
	}
	t, err := url.Parse(thumb)
	if err != nil || !strings.HasSuffix(t.Host, ".hdslb.com") {
		return ""
	}
	return "https://" + t.Host + t.Path + "@320w_180h_1c.jpg"
}
