//go:build uitest

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

// Test build only: fills the window with samples, clicks through it and saves pictures.

func shot(h uintptr, name string) {
	var s rect
	u32("GetClientRect", h, uintptr(unsafe.Pointer(&s)))
	mem := gdi("CreateCompatibleDC", 0)
	hd := struct {
		size         uint32
		w, h         int32
		planes, bits uint16
		rest         [6]uint32
	}{size: 40, w: s.r, h: -s.b, planes: 1, bits: 32}
	var bits uintptr
	bmp := gdi("CreateDIBSection", mem, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	old := gdi("SelectObject", mem, bmp)
	u32("SendMessageW", h, 0x317, mem, 0x0c)
	for c := u32("GetWindow", h, 5); c != 0; c = u32("GetWindow", c, 2) { // children at their real place
		if u32("GetWindowLongW", c, ^uintptr(15))&0x10000000 == 0 {
			continue
		}
		var r rect
		u32("GetWindowRect", c, uintptr(unsafe.Pointer(&r)))
		u32("MapWindowPoints", 0, h, uintptr(unsafe.Pointer(&r)), 2)
		gdi("SetViewportOrgEx", mem, uintptr(r.l), uintptr(r.t), 0)
		u32("SendMessageW", c, 0x317, mem, 0x0e)
		gdi("SetViewportOrgEx", mem, 0, 0, 0)
	}
	gdi("GdiFlush")
	b := make([]byte, int(s.r)*int(s.b)*4)
	call(kernel32, "RtlMoveMemory", uintptr(unsafe.Pointer(&b[0])), bits, uintptr(len(b)))
	gdi("SelectObject", mem, old)
	m := image.NewRGBA(image.Rect(0, 0, int(s.r), int(s.b)))
	for i := 0; i < len(b); i += 4 {
		m.Set(i/4%int(s.r), i/4/int(s.r), color.RGBA{b[i+2], b[i+1], b[i], 255})
	}
	f, _ := os.Create(filepath.Join(app.dir, name+".png"))
	png.Encode(f, m)
	f.Close()
	gdi("DeleteObject", bmp)
	gdi("DeleteDC", mem)
}

func testHook() {
	out, _ := os.Create(filepath.Join(app.dir, "ui.txt"))
	do := func(f func()) { c := make(chan int); w.post(func() { f(); close(c) }); <-c }
	size := func(ww, hh, dpi int32) {
		w.dpi = dpi
		w.dropFonts()
		w.style()
		u32("SetWindowPos", w.h, 0, 0, 0, uintptr(w.px(ww)), uintptr(w.px(hh)), 0x14)
	}
	snap := func(h uintptr, n string) { shot(h, n); shot(h, n) }
	click := func(id string) bool {
		for _, h := range w.hots {
			if h.id == id {
				l := uintptr(uint32((h.r.l+h.r.r)/2) | uint32((h.r.t+h.r.b)/2)<<16)
				u32("SendMessageW", w.h, 0x200, 0, l)
				u32("SendMessageW", w.h, 0x201, 1, l)
				u32("SendMessageW", w.h, 0x202, 0, l)
				return true
			}
		}
		return false
	}
	u32("ShowWindow", w.h, 5)
	u32("ShowWindow", w.h, 5)
	if b, err := os.ReadFile(filepath.Join(app.dir, "live.txt")); err == nil {
		go live(strings.Split(strings.TrimSpace(string(b)), "\n"), out, do, click)
		return
	}
	clickIn := func(page, id string) bool {
		if w.page != page {
			w.open(page)
		}
		for y := int32(0); y < 2000; y += 200 {
			w.scrollTo(y)
			snap(w.h, "x")
			if click(id) {
				return true
			}
		}
		return false
	}
	go func() {
		k := &choice{cover: "https://i.ytimg.com/vi/aqz-KE-bpKQ/mqdefault.jpg", url: "https://www.youtube.com/watch?v=x", kind: "yt", title: "Big Buck Bunny 60fps 4K - Official Blender Foundation Short Film", sub: "10:35"}
		for _, v := range []Variant{{Label: "2160p60", Size: 1 << 30}, {Label: "1440p60", Size: 620 << 20}, {Label: "1080p60", Size: 210 << 20}, {Label: "720p60", Size: 120 << 20}, {Label: "480p", Size: 52 << 20}, {Label: "360p", Size: 28 << 20}} {
			v.Group = "video"
			k.vs = append(k.vs, v)
		}
		k.vs = append(k.vs, Variant{Label: "M4A", Group: "audio", Size: 9 << 20}, Variant{Label: "MP3", Group: "audio", Size: 14 << 20})
		do(func() { size(960, 680, 96); snap(w.h, "empty") })
		go func() {
			for {
				runtime.GC()
				time.Sleep(3 * time.Millisecond)
			}
		}() // shake out memory mistakes
		app.mu.Lock()
		done := filepath.Join(app.dir, "ui.txt")
		for i := 0; i < 90; i++ {
			w.speeds = append(w.speeds, int64(20+15*math.Sin(float64(i)/7)+float64(i%5))<<20)
		}
		app.tasks = []*Task{
			{ID: "d1", Name: "OBS-Studio-32.1-Windows-Installer.exe", Status: "done", Size: 151 << 20, Out: done},
			{ID: "d2", Name: "夜晚嘅維港 4K 縮時攝影 – 由尖沙咀海旁望過去中環一帶嘅燈光匯演全程記錄.mp4", Status: "done", Size: 843 << 20, Out: "C:\\Users\\Public\\ogui\\h4.mp4", Note: "3840×2160" + tr(" · 有畫面有聲")},
			{ID: "d3", Name: "podcast-114.mp3", Status: "done", Size: 48 << 20, Out: "C:\\nope"},
			{ID: "e1", Name: "backup.zip", Status: "error", Err: tr("連線逾時"), Size: 90 << 20, Done: 30 << 20},
			{ID: "p1", Name: "lecture-07.mp4", Status: "paused", Size: 700 << 20, Done: 260 << 20},
			{ID: "r1", Name: "ubuntu-26.04-desktop-amd64.iso", Status: "running", Size: 6 << 30, Done: 4 << 30, Speed: 38 << 20, Conns: 8},
			{ID: "m1", Name: "影片.mp4", Status: "merging", SegTotal: 40, SegDone: 40},
		}
		app.mu.Unlock()
		do(func() { w.pick = k; snap(w.h, "list"); w.pick = nil })
		time.Sleep(4 * time.Second)
		do(func() { snap(w.h, "list") })
		for _, l := range []string{"en", "zh-Hans", "zh-Hant", "yue"} {
			do(func() {
				w.page = ""
				w.change(func(s *Settings) { s.Lang = l }, nil)
				w.pick = k
				snap(w.h, "pick-"+l)
				w.pick = nil
				w.open("set")
				snap(w.h, "set-"+l)
				w.scrollTo(1 << 20)
				snap(w.h, "set2-"+l)
				w.open("")
			})
		}
		do(func() {
			fmt.Fprintln(out, "settings by click:", clickIn("set", "themedark"), app.set.Theme, clickIn("set", "conns16"), app.set.Conns, clickIn("set", "limit2048"), app.set.Limit)
		})
		do(func() {
			fmt.Fprintln(out, "agent by click:", clickIn("set", "uafirefox"), app.set.UA)
			w.scrollTo(560)
			snap(w.h, "agent")
			fmt.Fprintln(out, "own agent:", clickIn("set", "uaown"), strings.Contains(windowText(w.uedit), "Firefox"))
			u32("SetWindowTextW", w.uedit, ws("My Tool/2.0"))
			w.scrollTo(560)
			snap(w.h, "agent-own")
			fmt.Fprintln(out, "own saved:", clickIn("set", "uaset"), app.set.UA, w.msg)
			u32("SetWindowTextW", w.uedit, ws("瀏覽器"))
			fmt.Fprintln(out, "bad refused:", clickIn("set", "uaset"), app.set.UA, w.msg)
			fmt.Fprintln(out, "automatic:", clickIn("set", "ua"), app.set.UA == "")
		})
		do(func() {
			w.scroll = 0
			snap(w.h, "dark-set")
			w.open("")
			w.pick = k
			snap(w.h, "dark")
			w.pick = nil
			w.open("video")
			snap(w.h, "dark-video")
		})
		time.Sleep(3 * time.Second)
		do(func() { snap(w.h, "dark-video"); w.open("") })
		do(func() { w.change(func(s *Settings) { s.Theme = "light" }, nil) })
		do(func() {
			size(520, 560, 96)
			w.pick = k
			w.msg = tr("網站今次要求登入。過一陣再試，或者喺瀏覽器撳 OroGet 圖示，開「用我嘅登入」")
			snap(w.h, "small")
			w.pick, w.msg = nil, ""
			clickIn("set", "uaown")
			w.scrollTo(0)
			snap(w.h, "small-set")
			w.scrollTo(1 << 20)
			snap(w.h, "small-set2")
			clickIn("set", "ua")
			w.open("")
		})
		do(func() { size(900, 620, 144); snap(w.h, "dpi150") })
		do(func() {
			size(960, 680, 96)
			snap(w.h, "x")
			fmt.Fprintln(out, "delete asks:", click("r1x"), w.armed == "r1")
			snap(w.h, "armed")
		})
		do(func() { fmt.Fprintln(out, "second press:", click("r1x")) })
		time.Sleep(700 * time.Millisecond)
		do(func() {
			app.mu.Lock()
			n := len(app.tasks)
			app.mu.Unlock()
			fmt.Fprintln(out, "tasks now 6:", n)
			snap(w.h, "x")
			fmt.Fprintln(out, "clear:", click("clear"))
		})
		time.Sleep(700 * time.Millisecond)
		do(func() {
			app.mu.Lock()
			n := len(app.tasks)
			app.mu.Unlock()
			fmt.Fprintln(out, "tasks now 3:", n)
			m := msgT{hwnd: w.edit, msg: 0x100, wp: 9}
			for i := 0; i < 3; i++ {
				w.key(&m)
			}
			snap(w.h, "focus")
			fmt.Fprintln(out, "focus:", w.focus)
			u32("SetWindowTextW", w.edit, ws("not a link"))
			w.submit()
		})
		time.Sleep(500 * time.Millisecond)
		do(func() {
			fmt.Fprintln(out, "bad link says:", w.msg)
			n := call(kernel32, "GetCurrentProcess")
			a := u32("GetGuiResources", n, 0)
			for i := 0; i < 300; i++ {
				w.redraw()
				u32("UpdateWindow", w.h)
			}
			t := time.Now()
			for i := 0; i < 100; i++ {
				dc := u32("GetDC", w.h)
				w.paint(dc)
				u32("ReleaseDC", w.h, dc)
			}
			fmt.Fprintln(out, "GDI objects before/after 400 paints:", a, u32("GetGuiResources", n, 0), "ms per paint:", float64(time.Since(t).Microseconds())/1e5)
		})
		out.Close()
		do(w.quit)
	}()
}

// live pastes real links into the window and presses the wanted quality: "url label" per line.
func live(lines []string, out *os.File, do func(func()), click func(string) bool) {
	for i, l := range lines {
		p := strings.Fields(l)
		for try := 0; try < 6; try++ {
			t0, found, said := time.Now(), false, ""
			do(func() { w.take2(p[0]) })
			for time.Since(t0) < 70*time.Second && !found && said == "" {
				time.Sleep(200 * time.Millisecond)
				do(func() { found, said = w.pick != nil && len(w.pick.vs) > 0, w.msg })
			}
			if !found {
				fmt.Fprintln(out, "try", try+1, p, said)
				time.Sleep(4 * time.Second)
				continue
			}
			do(func() {
				s := ""
				id := ""
				for j, v := range w.pick.vs {
					s += " | " + v.Label + " " + bytesText(v.Size)
					if v.Label == p[1] {
						id = fmt.Sprint("v", j)
					}
				}
				shot(w.h, fmt.Sprint("live", i))
				s = w.pick.title + s
				fmt.Fprintf(out, "%.1fs %s -> pressed %v\n", time.Since(t0).Seconds(), s, click(id))
			})
			break
		}
	}
	for t0 := time.Now(); time.Since(t0) < 60*time.Second; time.Sleep(300 * time.Millisecond) {
		if a, _ := app.rows(); len(a) == 0 {
			break
		}
	}
	do(func() { shot(w.h, "live-end") })
	a, f := app.rows()
	fmt.Fprintln(out, "unfinished", len(a), "finished", len(f))
	for _, r := range append(a, f...) {
		fmt.Fprintln(out, " ", r.name, "|", r.left)
	}
	out.Close()
	do(w.quit)
}
