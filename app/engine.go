package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Task struct {
	cover    string    // picture address, for the window only
	ID       string    `json:"id"`
	URL      string    `json:"url"`
	Page     string    `json:"page"`
	Name     string    `json:"name"`
	Dir      string    `json:"dir"`
	Out      string    `json:"out"`
	Kind     string    `json:"kind"` // http | hls | dash
	Variant  string    `json:"variant"`
	Status   string    `json:"status"` // queued running merging paused done error
	Err      string    `json:"err"`
	Note     string    `json:"note"`
	Size     int64     `json:"size"`
	Done     int64     `json:"done"`
	SegDone  int64     `json:"segDone"`
	SegTotal int64     `json:"segTotal"`
	Speed    int64     `json:"speed"`
	Conns    int32     `json:"conns"`
	Added    time.Time `json:"added"`
	Referer  string    `json:"referer"`
	Origin   string    `json:"origin"`
	UA       string    `json:"ua"`
	ETag     string    `json:"etag"`
	LastMod  string    `json:"lastMod"`
	Ranges   bool      `json:"ranges"`
	PieceLen int64     `json:"pieceLen"`
	Auto     bool      `json:"auto,omitempty"` // taken over from the browser, see guard.go
	Pieces   []int64   `json:"pieces,omitempty"`

	jar     http.CookieJar
	cookies []Cookie // YouTube only, memory only
	seat    string   // see AddReq
	grab    *grab    // YouTube pieces from the browser, see grab.go
	private bool     // from a private window: not saved
	cancel  context.CancelFunc
	idle    chan struct{} // closed when the runner has stopped
	last    int64
}

type fatalErr struct{ s string }

func (e fatalErr) Error() string     { return e.s }
func fatal(f string, a ...any) error { return fatalErr{fmt.Sprintf(tr(f), a...)} }
func isFatal(e error) bool           { var f fatalErr; return errors.As(e, &f) }

func (t *Task) client() *http.Client {
	return &http.Client{Transport: t.guard(), Jar: t.jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 10 {
			return errors.New(tr("轉址太多次"))
		}
		if f := t.refererFor(r.URL); f != "" {
			r.Header.Set("Referer", f)
		} else {
			r.Header.Del("Referer")
		}
		r.URL.User = nil // a site may not choose a name and password for the next one
		return nil
	}}
}

func (t *Task) req(ctx context.Context, u, rng string) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	if r.URL.Scheme != "http" && r.URL.Scheme != "https" {
		return nil, fatal("只支援 http / https 連結")
	}
	app.mu.Lock()
	ua := userAgent(app.set.UA, t.UA)
	app.mu.Unlock()
	r.Header.Set("User-Agent", ua)
	r.Header.Set("Accept", "*/*")
	r.Header.Set("Accept-Encoding", "identity")
	if f := t.refererFor(r.URL); f != "" {
		r.Header.Set("Referer", f)
	}
	if t.Origin != "" {
		r.Header.Set("Origin", t.Origin)
	}
	if rng != "" {
		r.Header.Set("Range", rng)
	}
	return r, nil
}

// refererFor does what browsers do: other sites than the one of the link only see the site name of the page, and plain http sees nothing.
func (t *Task) refererFor(u *url.URL) string {
	own, e1 := url.Parse(t.URL)
	p, e2 := url.Parse(t.Referer)
	if t.Referer == "" || e1 != nil || e2 != nil {
		return ""
	}
	if own.Scheme == u.Scheme && own.Host == u.Host { // just as the browser sent it
		return t.Referer
	}
	if p.Host == "" || (p.Scheme == "https" && u.Scheme != "https") {
		return ""
	}
	if p.Scheme == u.Scheme && p.Host == u.Host {
		return t.Referer
	}
	return p.Scheme + "://" + p.Host + "/"
}

const spare = 1 << 30 // a download leaves at least this much of the disk free

func statusErr(c int) error {
	switch c {
	case 401, 403, 410:
		return fatal("伺服器拒絕（%d）：連結可能過期或者要登入，返網頁重新撳一次下載", c)
	case 404:
		return fatal("搵唔到檔案（404）")
	}
	return fmt.Errorf(tr("伺服器回應 %d"), c)
}

// idleBody cancels the request when no data arrives for 30 seconds.
type idleBody struct {
	io.ReadCloser
	tm     *time.Timer
	cancel context.CancelFunc
}

func (b *idleBody) Read(p []byte) (int, error) {
	b.tm.Reset(30 * time.Second)
	n, err := b.ReadCloser.Read(p)
	b.tm.Stop()
	return n, err
}
func (b *idleBody) Close() error { b.tm.Stop(); b.cancel(); return b.ReadCloser.Close() }

func (t *Task) get(ctx context.Context, u, rng string, hdr ...string) (*http.Response, error) {
	c, cancel := context.WithCancel(ctx)
	r, err := t.req(c, u, rng)
	if err != nil {
		cancel()
		return nil, err
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	tm := time.AfterFunc(30*time.Second, cancel)
	resp, err := t.client().Do(r)
	tm.Stop()
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &idleBody{resp.Body, tm, cancel}
	return resp, nil
}

func rangeInfo(h string) (start, total int64, ok bool) {
	h, f := strings.CutPrefix(h, "bytes ")
	r, tot, g := strings.Cut(h, "/")
	a, _, k := strings.Cut(r, "-")
	if !f || !g || !k {
		return
	}
	start, e1 := strconv.ParseInt(a, 10, 64)
	total, e2 := strconv.ParseInt(tot, 10, 64)
	return start, total, e1 == nil && e2 == nil
}

type probeInfo struct {
	Size      int64
	Ranges    bool
	CT, Name  string
	ETag, Mod string
}

func (t *Task) probe(ctx context.Context) (*probeInfo, error) {
	resp, err := t.get(ctx, t.URL, "bytes=0-0")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	p := &probeInfo{Size: -1, CT: resp.Header.Get("Content-Type"), Name: nameFromResponse(resp, t.URL), Mod: resp.Header.Get("Last-Modified")}
	if e := resp.Header.Get("ETag"); !strings.HasPrefix(e, "W/") {
		p.ETag = e
	}
	switch resp.StatusCode {
	case 206:
		if _, tot, ok := rangeInfo(resp.Header.Get("Content-Range")); ok {
			p.Size, p.Ranges = tot, true
		}
	case 200:
		p.Size = resp.ContentLength
	case 416:
		p.Size = 0
	default:
		return nil, statusErr(resp.StatusCode)
	}
	return p, nil
}

func (t *Task) work() string { return filepath.Join(t.Dir, ".oroget", t.ID) }

func (t *Task) count(n int) { atomic.AddInt64(&t.Done, int64(n)); limit.wait(n) }

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (t *Task) runHTTP(ctx context.Context, conns int) error {
	p, err := t.probe(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.work(), 0o755); err != nil {
		return fatal("開唔到資料夾：%v", err)
	}
	part := filepath.Join(t.work(), "data.part")
	same := len(t.Pieces) > 0 && t.Size == p.Size && t.ETag == p.ETag && t.LastMod == p.Mod && p.Ranges && exists(part)
	if !same {
		app.mu.Lock()
		t.Size, t.ETag, t.LastMod, t.Ranges, t.Pieces = p.Size, p.ETag, p.Mod, p.Ranges, nil
		atomic.StoreInt64(&t.Done, 0)
		app.mu.Unlock()
		os.Remove(part)
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fatal("寫唔到檔案：%v", err)
	}
	defer f.Close()
	if !p.Ranges || p.Size <= 0 {
		err = t.single(ctx, f, p.Size)
	} else {
		if t.Pieces == nil {
			if free := freeSpace(t.Dir); free >= 0 && p.Size > free-spare {
				f.Close()
				os.RemoveAll(t.work())
				return fatal("磁碟空間不足")
			}
			if err := f.Truncate(p.Size); err != nil {
				return fatal("磁碟空間不足或者寫唔到：%v", err)
			}
			pl := min(max(p.Size/64, 1<<20), 32<<20)
			app.mu.Lock()
			t.PieceLen, t.Pieces = pl, make([]int64, (p.Size+pl-1)/pl)
			app.mu.Unlock()
		}
		err = t.multi(ctx, f, conns)
		if err != nil && ctx.Err() == nil && atomic.LoadInt64(&t.Done) == 0 { // nothing arrived: give the reserved space back
			f.Close()
			os.Remove(part)
			app.locked(func() { t.Pieces = nil })
		}
	}
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return fatal("寫入失敗：%v", err)
	}
	st, _ := f.Stat()
	f.Close()
	if t.Size >= 0 && st.Size() != t.Size {
		return fatal("檔案大細唔啱（%d / %d）", st.Size(), t.Size)
	}
	return t.finish(part, t.Name)
}

var placeMu sync.Mutex

// place moves a finished file into the folder. One at a time, so equal names never overwrite each other.
func place(src, dir, name string) (string, error) {
	placeMu.Lock()
	defer placeMu.Unlock()
	out := freePath(dir, harmless(dir, name))
	if err := os.Rename(src, out); err != nil {
		return "", fatal("搬唔到完成檔：%v", err)
	}
	return out, nil
}

func (t *Task) finish(src, name string) error {
	markWeb(src) // before the file shows up in the folder; the mark moves along
	out, err := place(src, t.Dir, name)
	if err != nil {
		return err
	}
	st, _ := os.Stat(out)
	app.mu.Lock()
	t.Out, t.Name, t.Pieces = out, filepath.Base(out), nil
	t.Size = st.Size()
	atomic.StoreInt64(&t.Done, st.Size())
	app.mu.Unlock()
	os.RemoveAll(t.work())
	os.Remove(filepath.Join(t.Dir, ".oroget"))
	return nil
}

func (t *Task) single(ctx context.Context, f *os.File, size int64) error {
	var err error
	for try := 0; try < 4 && ctx.Err() == nil; try++ {
		if try > 0 {
			sleepCtx(ctx, time.Duration(try)*2*time.Second)
		}
		atomic.StoreInt64(&t.Done, 0)
		f.Truncate(0)
		f.Seek(0, 0)
		var resp *http.Response
		if resp, err = t.get(ctx, t.URL, ""); err != nil {
			if isFatal(err) {
				return err
			}
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			if err = statusErr(resp.StatusCode); isFatal(err) {
				return err
			}
			continue
		}
		atomic.AddInt32(&t.Conns, 1)
		_, err = io.Copy(io.MultiWriter(f, counter{t}), resp.Body)
		atomic.AddInt32(&t.Conns, -1)
		resp.Body.Close()
		if err == nil {
			return nil
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

type counter struct{ t *Task }

func (c counter) Write(p []byte) (int, error) { c.t.count(len(p)); return len(p), nil }

func (t *Task) multi(ctx context.Context, f *os.File, conns int) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var mu sync.Mutex
	var queue []int
	var sum int64
	for i := range t.Pieces {
		sum += t.Pieces[i]
		if t.Pieces[i] < t.pieceSize(i) {
			queue = append(queue, i)
		}
	}
	atomic.StoreInt64(&t.Done, sum)
	workers := min(conns, len(queue))
	alive := workers
	var firstErr error
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			sleepCtx(ctx, time.Duration(w)*60*time.Millisecond)
			for ctx.Err() == nil {
				mu.Lock()
				if len(queue) == 0 {
					mu.Unlock()
					return
				}
				i := queue[0]
				queue = queue[1:]
				mu.Unlock()
				err := t.piece(ctx, f, i)
				if err == nil {
					continue
				}
				mu.Lock()
				queue = append([]int{i}, queue...)
				alive--
				if ctx.Err() == nil && (alive == 0 || isFatal(err)) && firstErr == nil {
					firstErr = err
					stop()
				}
				mu.Unlock()
				return // the server may allow fewer connections; the others carry on
			}
		}(w)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(queue) > 0 {
		return errors.New(tr("連線斷咗，未完成"))
	}
	return nil
}

func (t *Task) pieceSize(i int) int64 { return min(t.PieceLen, t.Size-int64(i)*t.PieceLen) }

func (t *Task) piece(ctx context.Context, f *os.File, i int) error {
	base, size := int64(i)*t.PieceLen, t.pieceSize(i)
	buf := make([]byte, 64<<10)
	var last error
	for fails := 0; fails < 5; fails++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if fails > 0 {
			sleepCtx(ctx, time.Duration(fails*fails)*500*time.Millisecond)
		}
		got := atomic.LoadInt64(&t.Pieces[i])
		if got >= size {
			return nil
		}
		var h []string
		if t.ETag != "" {
			h = []string{"If-Range", t.ETag}
		}
		resp, err := t.get(ctx, t.URL, fmt.Sprintf("bytes=%d-%d", base+got, base+size-1), h...)
		if err != nil {
			if isFatal(err) {
				return err
			}
			last = err
			continue
		}
		if resp.StatusCode == 200 {
			resp.Body.Close()
			return fatal("伺服器上面個檔案改咗，要重新下載")
		}
		if resp.StatusCode != 206 {
			resp.Body.Close()
			last = statusErr(resp.StatusCode)
			if resp.StatusCode == 403 && atomic.LoadInt64(&t.Done) > 0 {
				last = errors.New(last.Error()) // often a per-address connection cap: only this connection stops
			}
			if isFatal(last) {
				return last
			}
			continue
		}
		if s, tot, ok := rangeInfo(resp.Header.Get("Content-Range")); !ok || s != base+got || tot != t.Size {
			resp.Body.Close()
			return fatal("伺服器畀錯咗範圍，唔可以分段下載")
		}
		atomic.AddInt32(&t.Conns, 1)
		for got < size {
			n, e := resp.Body.Read(buf[:min(int64(len(buf)), size-got)])
			if n > 0 {
				if _, we := f.WriteAt(buf[:n], base+got); we != nil {
					atomic.AddInt32(&t.Conns, -1)
					resp.Body.Close()
					return fatal("寫唔到磁碟：%v", we)
				}
				got += int64(n)
				atomic.StoreInt64(&t.Pieces[i], got)
				t.count(n)
				fails = 0
			}
			if e != nil {
				last = e
				break
			}
		}
		atomic.AddInt32(&t.Conns, -1)
		resp.Body.Close()
		if got >= size {
			return nil
		}
	}
	return last
}
