package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A YouTube video that the browser is already playing comes in pieces from the extension (extension/stream.js).
// The pieces of picture and sound are written as they come and joined at the end. If the page goes away, "continue" uses yt-dlp.

type grab struct {
	mu    sync.Mutex
	files map[string]*os.File // "v", "a"
	open  bool                // the download has started and takes pieces
	ended bool
	stop  string // why the page gave up, "" = everything is there
	last  time.Time
	done  chan struct{}
}

func newGrab() *grab { return &grab{files: map[string]*os.File{}, done: make(chan struct{})} }

type Piece struct {
	Task  string `json:"task"`
	Track string `json:"track"`
	Data  []byte `json:"data"`
	End   bool   `json:"end"`
	Stop  string `json:"stop"`
}

// piece answers "wait" while the download is queued and "stop" when it was paused or removed.
func (a *App) piece(p *Piece) (map[string]any, error) {
	a.mu.Lock()
	t := a.find(p.Task)
	var g *grab
	if t != nil {
		if g = t.grab; g != nil && t.idle == nil && t.Status != "queued" { // stopped before its turn came
			t.grab, g = nil, nil
		}
	}
	a.mu.Unlock()
	if g == nil {
		return map[string]any{"stop": true}, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ended {
		return map[string]any{"stop": true}, nil
	}
	g.last = time.Now()
	if p.End {
		g.ended, g.stop = true, p.Stop
		close(g.done)
		return map[string]any{}, nil
	}
	if !g.open {
		return map[string]any{"wait": true}, nil
	}
	if p.Track != "v" && p.Track != "a" {
		return nil, fatal("片段格式有錯")
	}
	f := g.files[p.Track]
	if f == nil {
		var err error
		if f, err = os.Create(filepath.Join(t.work(), "grab."+p.Track)); err != nil {
			return nil, fatal("寫唔到檔案：%v", err)
		}
		g.files[p.Track] = f
	}
	if _, err := f.Write(p.Data); err != nil {
		g.ended, g.stop = true, "disk"
		close(g.done)
		return nil, fatal("寫唔到磁碟：%v", err)
	}
	atomic.AddInt64(&t.Done, int64(len(p.Data)))
	return map[string]any{"ms": limit.reserve(len(p.Data)).Milliseconds()}, nil // the page waits, to keep to the speed limit
}

func (g *grab) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.open = false
	if !g.ended {
		g.ended = true
		close(g.done)
	}
	for _, f := range g.files {
		f.Close()
	}
}

func grabError(s string) error {
	switch s {
	case "disk":
		return fatal("寫唔到磁碟，可能已經滿咗")
	case "page":
		return fatal("影片頁面關咗，未攞齊。返去條片再撳一次下載")
	case "quality":
		return fatal("YouTube 今次唔畀呢個畫質，揀第二個試下")
	case "other video":
		return fatal("頁面已經轉咗第二條片。播返想要嗰條幾秒，再撳下載")
	case "reload":
		return fatal("YouTube 要重新載入頁面。撳重新整理，播幾秒，再撳下載")
	case "proof":
		return fatal("YouTube 未信任呢個瀏覽器，只畀咗開頭一段。照常播多陣再試，或者撳繼續用另一個方法")
	case "network":
		return fatal("連線斷咗，未完成")
	}
	return fatal("YouTube 未畀晒成條片（%s）。過一陣再試，或者撳繼續用另一個方法", s)
}

func (t *Task) runGrab(ctx context.Context) (err error) {
	g, from := t.grab, time.Now()
	defer func() { // how it went, without a name or an address
		log.Printf("grab: %s stop=%.40q ok=%v %.1f MB in %.1f s", t.Variant, g.stop, err == nil, float64(atomic.LoadInt64(&t.Done))/1e6, time.Since(from).Seconds())
	}()
	defer func() { g.close(); app.locked(func() { t.grab = nil }) }()
	g.mu.Lock()
	g.open, g.last = true, time.Now()
	g.mu.Unlock()
	tk := time.NewTicker(2 * time.Second)
	defer tk.Stop()
	for wait := true; wait; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-g.done:
			wait = false
		case <-tk.C:
			g.mu.Lock()
			quiet := time.Since(g.last)
			g.mu.Unlock()
			if quiet > 2*time.Minute { // longer than its slowest retry
				return grabError("page")
			}
		}
	}
	g.close()
	if g.stop != "" {
		return grabError(g.stop)
	}
	app.setStatus(t, "merging")
	v, a := filepath.Join(t.work(), "grab.v"), filepath.Join(t.work(), "grab.a")
	in, out, args := []string{a}, "", []string{}
	ff := ffmpegPath()
	switch {
	case ff == "":
		return fatal("搵唔到 ffmpeg.exe，合併唔到影片同聲音")
	case t.Variant == "yt:mp3":
		out, args = ".mp3", []string{"-vn", "-c:a", "libmp3lame", "-q:a", "0"}
	case t.Variant == "yt:audio":
		out, args = ".m4a", []string{"-vn", "-c", "copy", "-movflags", "+faststart"}
		if rawExt(a) == ".webm" {
			out, args = ".mkv", []string{"-vn", "-c", "copy"}
		}
	default:
		in, out, args = []string{v}, ".mkv", []string{"-map", "0:v:0", "-c", "copy"}
		if exists(a) {
			in, args = []string{v, a}, []string{"-map", "0:v:0", "-map", "1:a:0", "-c", "copy"}
		}
		if rawExt(v) == ".mp4" && (!exists(a) || rawExt(a) == ".mp4") {
			out, args = ".mp4", append(args, "-movflags", "+faststart")
		}
	}
	full := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	for _, i := range in {
		full = append(full, "-protocol_whitelist", "file", "-i", i)
	}
	file := filepath.Join(t.work(), "out"+out)
	b, err := hidden(exec.CommandContext(ctx, ff, append(append(full, args...), file)...)).CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fatal("合併失敗：%s", strings.ToValidUTF8(string(b[:min(len(b), 150)]), ""))
	}
	if err := t.checkMedia(ctx, file, len(in) == 2 || in[0] == v); err != nil {
		return err
	}
	return t.finish(file, strings.TrimSuffix(t.Name, ".mp4")+out)
}
