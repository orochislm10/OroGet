package main

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
)

// What the window shows for one download, worked out away from the drawing code.

type row struct {
	id, name, icon, left, right string
	status                      string
	missing, bar, bad, muted    bool
	private                     bool
	cells                       []int64 // percent per part
	speed                       int64
	out, cover                  string
}

func bytesText(n int64) string {
	if n < 0 {
		return ""
	}
	f, i := float64(n), 0
	for f >= 1024 && i < 4 {
		f /= 1024
		i++
	}
	if i > 1 && f < 100 {
		return fmt.Sprintf("%.1f %s", f, []string{"B", "KB", "MB", "GB", "TB"}[i])
	}
	return fmt.Sprintf("%.0f %s", f, []string{"B", "KB", "MB", "GB", "TB"}[i])
}

func timeText(s float64) string {
	if s < 60 {
		return fmt.Sprintf(tr("%d 秒"), int(math.Ceil(s)))
	}
	if s < 3600 {
		return fmt.Sprintf(tr("%d 分鐘"), int(math.Ceil(s/60)))
	}
	return fmt.Sprintf(tr("%.1f 小時"), s/3600)
}

func clockText(s float64) string {
	n := int(s + .5)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

var kinds = []struct {
	icon string
	re   *regexp.Regexp
}{
	{"video", regexp.MustCompile(`(?i)\.(mp4|mkv|webm|mov|avi|flv|ts|m4v|wmv|m3u8|mpd)$`)}, {"audio", regexp.MustCompile(`(?i)\.(mp3|m4a|flac|wav|ogg|aac|opus|weba)$`)},
	{"image", regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp|bmp|svg)$`)}, {"zip", regexp.MustCompile(`(?i)\.(zip|rar|7z|gz|tar|xz|iso)$`)}, {"app", regexp.MustCompile(`(?i)\.(exe|msi|apk|dmg|bat)$`)},
}

func joinDot(p ...string) string {
	var o []string
	for _, s := range p {
		if s != "" {
			o = append(o, s)
		}
	}
	return strings.Join(o, " · ")
}

// makeRow is called with app.mu held.
func makeRow(t *Task) row {
	done, sd, st := atomic.LoadInt64(&t.Done), atomic.LoadInt64(&t.SegDone), atomic.LoadInt64(&t.SegTotal)
	r := row{id: t.ID, name: t.Name, icon: "file", status: t.Status, out: t.Out, cover: t.cover, private: t.private}
	if program(t.Name) {
		r.icon = "app"
	}
	for _, k := range kinds {
		if k.re.MatchString(t.Name) {
			r.icon = k.icon
			break
		}
	}
	if t.Status == "done" {
		if r.missing = !exists(t.Out); r.missing {
			r.left = tr("檔案已經搬走或者刪除")
		} else {
			r.left = joinDot(bytesText(t.Size), t.Note)
		}
		return r
	}
	f := 0.0
	if st > 0 {
		f = float64(sd) / float64(st)
	} else if t.Size > 0 {
		f = min(float64(done)/float64(t.Size), 1)
	}
	if r.cells = t.pieceMap(); r.cells == nil {
		r.cells = []int64{int64(f * 100)}
	}
	r.bar, r.muted = true, t.Status == "paused" || t.Status == "error"
	if t.Status == "running" {
		r.speed = t.Speed
	}
	switch t.Status {
	case "error":
		r.bad, r.left, r.bar = true, t.Err, done > 0
	case "queued":
		r.left = tr("等緊前面嘅下載")
	case "merging":
		r.left = tr("合併緊影片…")
	case "paused":
		r.left = tr("已暫停")
	default:
		if t.Speed == 0 {
			r.left = tr("連接緊…")
			break
		}
		left := t.Size - done
		if st > 0 {
			left = 0
			if sd > 0 {
				left = done / sd * (st - sd)
			}
		}
		eta, con := "", ""
		if left > 0 && t.Speed > 1000 {
			eta = fmt.Sprintf(tr("剩返 %s"), timeText(float64(left)/float64(t.Speed)))
		}
		if n := atomic.LoadInt32(&t.Conns); n > 0 {
			con = fmt.Sprintf(tr("%d 線程"), n)
		}
		r.left = joinDot(bytesText(t.Speed)+"/s", eta, con)
	}
	if t.Status != "error" || done > 0 {
		if st > 0 {
			r.right = fmt.Sprintf("%.0f%%", math.Floor(f*100))
		} else if t.Size > 0 {
			r.right = fmt.Sprintf("%.0f%% · %s", math.Floor(f*100), bytesText(t.Size))
		} else if done > 0 {
			r.right = bytesText(done)
		}
	}
	return r
}

// rows returns the unfinished and the finished downloads, newest first.
func (a *App) rows() (act, fin []row) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := len(a.tasks) - 1; i >= 0; i-- {
		if t := a.tasks[i]; t.Status == "done" {
			fin = append(fin, makeRow(t))
		} else {
			act = append(act, makeRow(t))
		}
	}
	return
}

// shorten takes letters out of the middle until the name fits, so the ending that tells what a file is always shows.
func shorten(name string, fits func(string) bool) string {
	if fits(name) {
		return name
	}
	r := []rune(name)
	tail := min(len([]rune(ext(name)))+6, len(r)/2)
	lo, hi := 0, len(r)-tail // the longest beginning that fits
	for lo < hi {
		if m := (lo + hi + 1) / 2; fits(string(r[:m]) + "…" + string(r[len(r)-tail:])) {
			lo = m
		} else {
			hi = m - 1
		}
	}
	return string(r[:lo]) + "…" + string(r[len(r)-tail:])
}

var linkRe = regexp.MustCompile(`(?i)https?://[^\s<>"]+`)

func linksIn(s string) []string {
	l := linkRe.FindAllString(s, 20)
	return l
}

// hasChoice tells whether a link should first show its qualities.
func hasChoice(u string) bool {
	if s, _ := siteURL(u); s != "" {
		return true
	}
	e := strings.ToLower(filepath.Ext(strings.SplitN(strings.SplitN(u, "?", 2)[0], "#", 2)[0]))
	return e == ".m3u8" || e == ".mpd"
}

// changed reports finished and failed downloads since the last call, for the notification.
func (a *App) changed(was map[string]string) (names []string, failed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range a.tasks {
		if o := was[t.ID]; o != "" && o != t.Status && o != "done" && (t.Status == "done" || t.Status == "error") {
			n := t.Name
			if t.private { // Windows keeps notifications on disk
				n = tr("私人視窗嘅下載")
			}
			names, failed = append(names, n), t.Status == "error"
		}
		was[t.ID] = t.Status
	}
	return
}
