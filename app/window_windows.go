package main

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// The main window, drawn directly with GDI and GDI+. Nothing is redrawn while nothing changes.

func init() { runtime.LockOSThread() } // main keeps the window thread

const (
	className = "OroGetMain"
	wmPost    = 0x8001
	wmShow    = 0x8002
	wmTray    = 0x8003
)

type hot struct { // a place that can be clicked
	r        rect
	id, tip  string
	do       func()
	scrolled bool // part of the list
}

type win struct {
	h, edit, tips, icon uintptr
	dpi                 int32
	fonts               map[string]uintptr
	token               uintptr // GDI+
	hots                []hot
	hover, press, focus string
	scroll, content     int32
	listTop             int32
	listBox             rect // the part that scrolls
	msg                 string
	busy                bool
	pick                *choice
	look                int
	armed               string // download waiting for the second press on delete
	armedAt             time.Time
	sig                 string
	was                 map[string]string
	quitting, told      bool
	tray                notifyIcon
	page                string // sidebar choice: "" all, act, fin, video, audio, file, set
	pics                map[string]pic
	speeds              []int64
	diskFree, diskAll   int64
	diskAt              time.Time
	pedit, uedit        uintptr // proxy box, User-Agent box
	proxyAt, agentAt    rect
	ownProxy, ownAgent  bool
	auto                bool
	updMsg              string

	mu   sync.Mutex
	todo []func()
}

var w = &win{was: map[string]string{}, fonts: map[string]uintptr{}, pics: map[string]pic{}}

const speedKeep = 120 // half seconds

func rgb(h uint32) uint32 { return h>>16&255 | h&0xff00 | h&255<<16 }

func (w *win) px(n int32) int32 { return n * w.dpi / 96 }

func face() string {
	switch lang() {
	case "zh-Hans":
		return "Microsoft YaHei UI"
	case "yue", "zh-Hant":
		return "Microsoft JhengHei UI"
	}
	return "Segoe UI"
}

func (w *win) font(size int32, bold bool, name string) uintptr {
	key := fmt.Sprint(size, bold, name)
	if f := w.fonts[key]; f != 0 {
		return f
	}
	weight := uintptr(400)
	if bold {
		weight = 600
		if name != "Segoe UI" {
			weight = 700
		}
	}
	f := gdi("CreateFontW", uintptr(-w.px(size)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, ws(name))
	w.fonts[key] = f
	return f
}

func (w *win) dropFonts() {
	for k, f := range w.fonts {
		gdi("DeleteObject", f)
		delete(w.fonts, k)
	}
}

// ---- drawing ----

type canvas struct {
	dc, g uintptr
	clip  rect
}

func (c *canvas) fill(r rect, col uint32) {
	b := gdi("CreateSolidBrush", uintptr(col))
	u32("FillRect", c.dc, uintptr(unsafe.Pointer(&r)), b)
	gdi("DeleteObject", b)
}

func f32(f float32) uintptr { return uintptr(math.Float32bits(f)) }

func roundPath(r rect, rad int32) uintptr {
	d := min(rad*2, r.w(), r.h())
	var path uintptr
	call(gdip, "GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	arc := func(x, y int32, a float32) {
		call(gdip, "GdipAddPathArcI", path, uintptr(x), uintptr(y), uintptr(d), uintptr(d), f32(a), f32(90))
	}
	if d < 2 {
		call(gdip, "GdipAddPathRectangleI", path, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()))
		return path
	}
	arc(r.l, r.t, 180)
	arc(r.r-d, r.t, 270)
	arc(r.r-d, r.b-d, 0)
	arc(r.l, r.b-d, 90)
	call(gdip, "GdipClosePathFigure", path)
	return path
}

// round fills a smooth rounded box; line draws only its border.
func (c *canvas) round(r rect, rad int32, col uint32, line bool) {
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	argb, tool := uintptr(0xff000000|rgb(col)), uintptr(0)
	if line {
		r.r--
		r.b--
		path := roundPath(r, rad)
		call(gdip, "GdipCreatePen1", argb, f32(1), 2, uintptr(unsafe.Pointer(&tool)))
		call(gdip, "GdipDrawPath", c.g, tool, path)
		call(gdip, "GdipDeletePen", tool)
		call(gdip, "GdipDeletePath", path)
		return
	}
	path := roundPath(r, rad)
	call(gdip, "GdipCreateSolidFill", argb, uintptr(unsafe.Pointer(&tool)))
	call(gdip, "GdipFillPath", c.g, tool, path)
	call(gdip, "GdipDeleteBrush", tool)
	call(gdip, "GdipDeletePath", path)
}

const (
	left   = 0x24 | 0x8000 | 0x800 // one line, middle, end dots, no & marks
	center = left | 1
	right  = left | 2
	wrap   = 0x10 | 0x800
)

func (c *canvas) text(s string, r rect, f uintptr, col uint32, how uint32) {
	if s == "" {
		return
	}
	u, _ := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	gdi("SelectObject", c.dc, f)
	gdi("SetTextColor", c.dc, uintptr(col))
	u32("DrawTextW", c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), uintptr(how))
}

// measure gives the size of a text, wrapped to a width when width > 0.
func (c *canvas) measure(s string, f uintptr, width int32) (int32, int32) {
	u, _ := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	gdi("SelectObject", c.dc, f)
	r, how := rect{0, 0, width, 0}, uintptr(0x400|0x800|0x20)
	if width > 0 {
		how = 0x400 | wrap
	}
	u32("DrawTextW", c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), how)
	return r.w(), r.h()
}

var glyphs = map[string]string{"gear": "\uE713", "pause": "\uE769", "play": "\uE768", "retry": "\uE72C", "folder": "\uE838", "x": "\uE711", "video": "\uE714", "audio": "\uE8D6", "image": "\uE8B9", "zip": "\uE7B8", "app": "\uECAA", "file": "\uE8A5", "down": "\uE896", "link": "\uE71B", "all": "\uE8FD", "done": "\uE73E"}

func (w *win) glyph(c *canvas, name string, r rect, size int32, col uint32) {
	c.text(glyphs[name], r, w.font(size, false, "Segoe MDL2 Assets"), col, center)
}

func (w *win) add(r rect, id, tip string, scrolled bool, do func()) (hover bool) {
	if scrolled { // hidden behind the top bar
		if r.b <= w.listTop {
			return false
		}
		r.t = max(r.t, w.listTop)
	}
	w.hots = append(w.hots, hot{r, id, tip, do, scrolled})
	return w.hover == id
}

func (w *win) ring(c *canvas, r rect, id string, rad int32) {
	if w.focus == id {
		c.round(rect{r.l - 1, r.t - 1, r.r + 1, r.b + 1}, rad+1, cInk, true)
	}
}

func (w *win) iconButton(c *canvas, x, y int32, icon, id, tip string, scrolled bool, do func()) {
	r := rect{x, y, x + w.px(36), y + w.px(36)}
	col := cDim
	if w.add(r, id, tip, scrolled, do) {
		c.round(r, w.px(9), cHover, false)
		if col = cInk; contrast {
			col = cOn
		}
	}
	w.glyph(c, icon, r, 16, col)
	w.ring(c, r, id, w.px(9))
}

func (w *win) paint(dc uintptr) {
	var s rect
	u32("GetClientRect", w.h, uintptr(unsafe.Pointer(&s)))
	if s.r == 0 || s.b == 0 {
		return
	}
	mem := gdi("CreateCompatibleDC", dc)
	bmp := gdi("CreateCompatibleBitmap", dc, uintptr(s.r), uintptr(s.b))
	old := gdi("SelectObject", mem, bmp)
	c := &canvas{dc: mem}
	call(gdip, "GdipCreateFromHDC", mem, uintptr(unsafe.Pointer(&c.g)))
	call(gdip, "GdipSetSmoothingMode", c.g, 4)
	w.draw(c, s)
	call(gdip, "GdipDeleteGraphics", c.g)
	gdi("BitBlt", dc, 0, 0, uintptr(s.r), uintptr(s.b), mem, 0, 0, 0xCC0020)
	gdi("SelectObject", mem, old)
	gdi("DeleteObject", bmp)
	gdi("DeleteDC", mem)
	w.scrollBar(s.b - w.listTop)
}

func (w *win) scrollBar(page int32) {
	m := max(0, w.content-page)
	if w.scroll > m {
		w.scroll = m
		w.redraw()
	}
	si := scrollInfo{size: 28, mask: 7, max: max(0, w.content-1), page: uint32(max(page, 0)), pos: w.scroll}
	u32("SetScrollInfo", w.h, 1, uintptr(unsafe.Pointer(&si)), 1)
}

func (w *win) scrollTo(n int32) {
	var s rect
	u32("GetClientRect", w.h, uintptr(unsafe.Pointer(&s)))
	if n = min(max(n, 0), max(0, w.content-(s.b-w.listTop))); n != w.scroll {
		w.scroll = n
		w.redraw()
	}
}

func (w *win) redraw() { u32("InvalidateRect", w.h, 0, 0) }

// ---- actions ----

// post runs f on the window thread.
func (w *win) post(f func()) {
	w.mu.Lock()
	w.todo = append(w.todo, f)
	w.mu.Unlock()
	user32.NewProc("PostMessageW").Call(w.h, wmPost, 0, 0)
}

func (w *win) act(id, do string) {
	go func() {
		err := app.act(id, do)
		w.post(func() {
			if err != nil {
				w.msg = friendly(err)
			}
			w.sig = ""
			w.refresh()
		})
	}()
}

func (w *win) submit() {
	if s := strings.TrimSpace(windowText(w.edit)); s != "" {
		w.take2(s)
	} else {
		u32("SetFocus", w.edit)
	}
}

// take2 handles what the user typed or pasted.
func (w *win) take2(s string) {
	l := linksIn(s)
	if len(l) == 0 {
		l = []string{s}
	}
	w.msg = ""
	if len(l) == 1 && hasChoice(l[0]) {
		w.lookup(l[0])
		return
	}
	u32("SetWindowTextW", w.edit, ws(""))
	go func() {
		for _, u := range l {
			c, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			_, err := app.add(c, &AddReq{URL: u})
			cancel()
			w.post(func() {
				if err != nil {
					w.msg = friendly(err)
					if len(l) == 1 {
						u32("SetWindowTextW", w.edit, ws(u))
					}
				}
				w.sig = ""
				w.refresh()
			})
		}
	}()
}

func (w *win) lookup(u string) {
	w.look++
	my := w.look
	if w.page == "set" {
		w.page = ""
	}
	w.pick, w.scroll = &choice{title: tr("睇緊有咩畫質…"), sub: tr("大約要幾秒")}, 0
	w.redraw()
	go func() {
		k, err := chooseFrom(u)
		w.post(func() {
			if my != w.look {
				return
			}
			if err != nil {
				w.pick, w.msg = nil, friendly(err)
				u32("SetWindowTextW", w.edit, ws(u))
			} else {
				w.pick = k
				if strings.TrimSpace(windowText(w.edit)) == u {
					u32("SetWindowTextW", w.edit, ws(""))
				}
			}
			w.redraw()
		})
	}()
}

func (w *win) take(k *choice, v Variant) {
	w.look++
	w.pick = nil
	if w.page != "act" {
		w.page = "" // so the new download is in view
	}
	go func() {
		c, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		q := &AddReq{URL: k.url, Kind: k.kind, Variant: v.ID}
		if k.kind == "yt" {
			q.Name = k.title + ".mp4"
		}
		_, err := app.add(c, q)
		w.post(func() {
			if err != nil {
				w.msg = friendly(err)
			}
			w.sig = ""
			w.refresh()
		})
	}()
}

// refresh redraws only when something visible changed.
func (w *win) refresh() {
	if names, bad := app.changed(w.was); len(names) > 0 && (u32("IsWindowVisible", w.h) == 0 || u32("GetForegroundWindow") != w.h) {
		t := tr("下載完成")
		if bad {
			t = tr("下載失敗")
		}
		w.balloon(t, names[len(names)-1])
	}
	if w.armed != "" && time.Since(w.armedAt) > 3*time.Second {
		w.armed, w.sig = "", ""
	}
	if u32("IsWindowVisible", w.h) == 0 {
		return
	}
	a, f := app.rows()
	sum := int64(0)
	for _, r := range a {
		sum += r.speed
	}
	if w.speeds = append(w.speeds, sum); len(w.speeds) > speedKeep {
		w.speeds = w.speeds[1:]
	}
	if time.Since(w.diskAt) > 10*time.Second {
		w.disk()
	}
	if s := fmt.Sprint(a, f, w.msg, w.pick, w.armed, w.diskFree>>26); s != w.sig {
		w.sig = s
		w.redraw()
	}
}

// ---- tray ----

func (w *win) trayAdd() {
	w.tray = notifyIcon{hwnd: w.h, id: 1, flags: 7, msg: wmTray, icon: w.icon}
	w.tray.size = uint32(unsafe.Sizeof(w.tray))
	copyText(w.tray.tip[:], "OroGet")
	call(shell32, "Shell_NotifyIconW", 0, uintptr(unsafe.Pointer(&w.tray)))
}

func (w *win) balloon(title, text string) {
	n := w.tray
	n.flags, n.infoFlags = 0x10, 1
	copyText(n.infoTitle[:], title)
	copyText(n.info[:], text)
	call(shell32, "Shell_NotifyIconW", 1, uintptr(unsafe.Pointer(&n)))
}

func (w *win) trayMenu() {
	m := u32("CreatePopupMenu")
	u32("AppendMenuW", m, 0, 1, ws(tr("打開 OroGet")))
	u32("AppendMenuW", m, 0, 2, ws(tr("結束 OroGet")))
	u32("SetMenuDefaultItem", m, 1, 0)
	var p point
	u32("GetCursorPos", uintptr(unsafe.Pointer(&p)))
	u32("SetForegroundWindow", w.h)
	switch u32("TrackPopupMenu", m, 0x100, uintptr(p.x), uintptr(p.y), 0, w.h, 0) {
	case 1:
		w.show()
	case 2:
		w.quit()
	}
	u32("DestroyMenu", m)
}

func (w *win) show() {
	if u32("IsIconic", w.h) != 0 {
		u32("ShowWindow", w.h, 9)
	}
	u32("ShowWindow", w.h, 5)
	u32("SetForegroundWindow", w.h)
	w.sig = ""
	w.refresh()
}

func (w *win) quit() {
	w.quitting = true
	u32("DestroyWindow", w.h)
}

// ---- messages ----

func (w *win) at(x, y int32) *hot {
	for i := len(w.hots) - 1; i >= 0; i-- {
		if w.hots[i].r.has(x, y) && !(w.hots[i].scrolled && y < w.listTop) {
			return &w.hots[i]
		}
	}
	return nil
}

func (w *win) setHover(h *hot) {
	id, tip := "", ""
	if h != nil {
		id, tip = h.id, h.tip
	}
	if id == w.hover {
		return
	}
	w.hover = id
	ti := toolInfo{hwnd: w.h, id: 1, text: wstr(tip)}
	ti.size = uint32(unsafe.Sizeof(ti))
	if h != nil {
		ti.r = h.r
	}
	u32("SendMessageW", w.tips, 0x41c, 0, 0)
	u32("SendMessageW", w.tips, 0x434, 0, uintptr(unsafe.Pointer(&ti)))
	u32("SendMessageW", w.tips, 0x439, 0, uintptr(unsafe.Pointer(&ti)))
	w.redraw()
}

// tab moves the keyboard focus: the link box first, then every button.
func (w *win) tab(back bool) {
	n, i := len(w.hots), -1
	if w.focus != "" {
		for k, h := range w.hots {
			if h.id == w.focus {
				i = k
			}
		}
	}
	if back {
		if i--; i < -1 {
			i = n - 1
		}
	} else if i++; i >= n {
		i = -1
	}
	if i < 0 && w.page != "set" {
		w.focus = ""
		u32("SetFocus", w.edit)
	} else {
		i = max(i, 0)
		w.focus = w.hots[i].id
		if h := w.hots[i]; h.scrolled { // bring it into view
			var s rect
			u32("GetClientRect", w.h, uintptr(unsafe.Pointer(&s)))
			if h.r.b > s.b {
				w.scrollTo(w.scroll + h.r.b - s.b + w.px(20))
			} else if h.r.t < w.listTop+w.px(10) {
				w.scrollTo(w.scroll - w.px(80))
			}
		}
		u32("SetFocus", w.h)
	}
	w.redraw()
}

// key handles keys before the controls see them.
func (w *win) key(m *msgT) bool {
	if m.msg != 0x100 || (m.hwnd != w.h && m.hwnd != w.edit && m.hwnd != w.pedit && m.hwnd != w.uedit) {
		return false
	}
	down := func(k uintptr) bool { return u32("GetKeyState", k)&0x8000 != 0 }
	switch {
	case m.wp == 9:
		w.tab(down(0x10))
	case m.wp == 'V' && down(0x11) && m.hwnd != w.pedit && m.hwnd != w.uedit && (m.hwnd == w.h || windowText(w.edit) == ""):
		s := clipboardText(w.h)
		if len(linksIn(s)) == 0 {
			return false
		}
		w.take2(s)
	case m.wp == 13 && m.hwnd == w.pedit:
		w.saveProxy()
		w.redraw()
	case m.wp == 13 && m.hwnd == w.uedit:
		w.saveAgent()
		w.redraw()
	case m.wp == 13 && m.hwnd == w.edit:
		w.submit()
	case (m.wp == 13 || m.wp == 32) && m.hwnd == w.h && w.focus != "":
		for _, h := range w.hots {
			if h.id == w.focus {
				h.do()
				w.redraw()
				break
			}
		}
	case m.wp == 27 && w.pick != nil:
		w.look++
		w.pick = nil
		w.redraw()
	case m.wp == 33 || m.wp == 34:
		w.scrollTo(w.scroll + w.px(300)*int32(int(m.wp)*2-67))
	default:
		return false
	}
	return true
}

func lo(l uintptr) int32 { return int32(int16(l)) }
func hi(l uintptr) int32 { return int32(int16(l >> 16)) }

func wndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	if w.h == 0 {
		w.h = h
	}
	switch m {
	case 0x0f: // paint
		var ps paintStruct
		dc := u32("BeginPaint", h, uintptr(unsafe.Pointer(&ps)))
		w.paint(dc)
		u32("EndPaint", h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x318: // asked to draw into a picture
		w.paint(wp)
		return 0
	case 0x14: // the whole window is painted in one go
		return 1
	case 0x05:
		w.redraw()
		return 0
	case 0x24: // smallest size
		if w.dpi > 0 {
			mm := (*[5]point)(unsafe.Pointer(lp))
			mm[3] = point{w.px(480), w.px(420)}
		}
		return 0
	case 0x02e0: // moved to a screen with another scale
		w.dpi = lo(wp)
		w.dropFonts()
		w.style()
		r := (*rect)(unsafe.Pointer(lp))
		u32("SetWindowPos", h, 0, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 0x14)
		return 0
	case 0x1a, 0x15: // colours or theme changed
		setColours()
		w.redraw()
	case 0x133: // text box colours
		bg := cSoft
		if lp == w.edit {
			bg = cCard
		}
		gdi("SetTextColor", wp, uintptr(cInk))
		gdi("SetBkColor", wp, uintptr(bg))
		gdi("SetDCBrushColor", wp, uintptr(bg))
		return gdi("GetStockObject", 18)
	case 0x20: // cursor
		if lo(lp) == 1 && wp == h {
			c := uintptr(32512)
			if w.hover != "" {
				c = 32649
			}
			u32("SetCursor", u32("LoadCursorW", 0, c))
			return 1
		}
	case 0x200:
		w.setHover(w.at(lo(lp), hi(lp)))
		tme := struct {
			size, flags uint32
			h           uintptr
			t           uint32
		}{24, 2, h, 0}
		u32("TrackMouseEvent", uintptr(unsafe.Pointer(&tme)))
		return 0
	case 0x2a3:
		w.setHover(nil)
		return 0
	case 0x201:
		u32("SetFocus", h)
		w.focus, w.press = "", ""
		if b := w.at(lo(lp), hi(lp)); b != nil {
			w.press = b.id
		}
		w.redraw()
		return 0
	case 0x202:
		if b := w.at(lo(lp), hi(lp)); b != nil && b.id == w.press {
			w.press = ""
			b.do()
			w.redraw()
		}
		return 0
	case 0x20a:
		w.scrollTo(w.scroll - hi(wp)*w.px(90)/120)
		return 0
	case 0x115:
		si := scrollInfo{size: 28, mask: 0x17}
		u32("GetScrollInfo", h, 1, uintptr(unsafe.Pointer(&si)))
		to := map[uintptr]int32{0: w.scroll - w.px(40), 1: w.scroll + w.px(40), 2: w.scroll - int32(si.page), 3: w.scroll + int32(si.page), 4: si.trackPos, 5: si.trackPos, 6: 0, 7: 1 << 30}
		if n, ok := to[wp&0xffff]; ok {
			w.scrollTo(n)
		}
		return 0
	case 0x113:
		w.refresh()
		return 0
	case wmPost:
		w.mu.Lock()
		l := w.todo
		w.todo = nil
		w.mu.Unlock()
		for _, f := range l {
			f()
		}
		return 0
	case wmShow:
		w.show()
		return 0
	case wmTray:
		switch lp & 0xffff {
		case 0x202, 0x405:
			w.show()
		case 0x205:
			w.trayMenu()
		}
		return 0
	case 0x16: // Windows is shutting down or the user signs out: this is the last chance to tidy up
		if wp != 0 {
			shutdown()
		}
		return 0
	case 0x10: // closing only hides: downloads go on
		if !w.quitting {
			u32("ShowWindow", h, 0)
			if !w.told {
				w.told = true
				w.balloon(tr("OroGet 仲喺度行緊"), tr("撳呢個圖示就可以打開返。右擊可以結束。"))
			}
			return 0
		}
	case 0x02:
		call(shell32, "Shell_NotifyIconW", 2, uintptr(unsafe.Pointer(&w.tray)))
		u32("PostQuitMessage", 0)
		return 0
	}
	if taskbarMsg != 0 && m == taskbarMsg { // Explorer restarted
		w.trayAdd()
		return 0
	}
	return u32("DefWindowProcW", h, uintptr(m), wp, lp)
}

var taskbarMsg uint32

// style applies fonts and texts that depend on language and scale.
func (w *win) style() {
	u32("SendMessageW", w.edit, 0x30, w.font(16, false, face()), 1)
	u32("SendMessageW", w.pedit, 0x30, w.font(14, false, face()), 1)
	u32("SendMessageW", w.uedit, 0x30, w.font(14, false, face()), 1)
	u32("SendMessageW", w.uedit, 0x1501, 1, ws("Mozilla/5.0 (…)"))
	u32("SendMessageW", w.pedit, 0x1501, 1, ws("http://127.0.0.1:7890"))
	u32("SendMessageW", w.edit, 0x1501, 1, ws(tr("貼上檔案、YouTube 或者 Bilibili 連結")))
}

func runWindow(show bool) {
	inst := call(kernel32, "GetModuleHandleW", 0)
	in := struct {
		v    uint32
		cb   uintptr
		a, b int32
	}{v: 1}
	call(gdip, "GdiplusStartup", uintptr(unsafe.Pointer(&w.token)), uintptr(unsafe.Pointer(&in)), 0)
	call(ole32, "OleInitialize", 0)
	icc := [2]uint32{8, 0xffff}
	call(comctl32, "InitCommonControlsEx", uintptr(unsafe.Pointer(&icc)))
	w.icon = u32("LoadIconW", inst, 1)
	taskbarMsg = uint32(u32("RegisterWindowMessageW", ws("TaskbarCreated")))
	cls := wndClass{proc: syscall.NewCallback(func(h, m, wp, lp uintptr) uintptr { return wndProc(h, uint32(m), wp, lp) }), inst: inst, icon: w.icon, name: wstr(className), smallIcon: w.icon}
	cls.size = uint32(unsafe.Sizeof(cls))
	u32("RegisterClassExW", uintptr(unsafe.Pointer(&cls)))
	const def = 0x80000000
	u32("CreateWindowExW", 0, ws(className), ws("OroGet"), 0x00CF0000|0x02000000|0x00200000, def, def, 800, 700, 0, 0, inst, 0)
	if w.dpi = int32(u32("GetDpiForWindow", w.h)); w.dpi == 0 {
		w.dpi = 96
	}
	u32("SetWindowPos", w.h, 0, 0, 0, uintptr(w.px(960)), uintptr(w.px(680)), 0x16)
	w.edit = u32("CreateWindowExW", 0, ws("EDIT"), 0, 0x50000080, 0, 0, 10, 10, w.h, 100, inst, 0)
	w.pedit = u32("CreateWindowExW", 0, ws("EDIT"), 0, 0x40000080, 0, 0, 10, 10, w.h, 101, inst, 0)
	w.uedit = u32("CreateWindowExW", 0, ws("EDIT"), 0, 0x40000080, 0, 0, 10, 10, w.h, 102, inst, 0)
	u32("SendMessageW", w.uedit, 0xC5, 500, 0) // longest text
	w.tips = u32("CreateWindowExW", 8, ws("tooltips_class32"), 0, 0x80000001, 0, 0, 0, 0, w.h, 0, inst, 0)
	ti := toolInfo{flags: 0x10, hwnd: w.h, id: 1, text: wstr("")}
	ti.size = uint32(unsafe.Sizeof(ti))
	u32("SendMessageW", w.tips, 0x432, 0, uintptr(unsafe.Pointer(&ti)))
	setColours()
	w.style()
	w.disk()
	go picWorker()
	w.trayAdd()
	app.changed(w.was)
	u32("SetTimer", w.h, 1, 500, 0)
	go func() { <-app.quit; w.post(w.quit) }()
	if ffmpegPath() == "" {
		w.msg = tr("搵唔到 ffmpeg.exe，串流影片轉唔到 mp4")
	}
	if show {
		w.show()
		u32("SetFocus", w.edit)
	}
	testHook()
	var m msgT
	for int32(u32("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if w.key(&m) {
			continue
		}
		u32("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		u32("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}

// showWindow may be called from any thread.
func showWindow() { user32.NewProc("PostMessageW").Call(w.h, wmShow, 0, 0) }

// showExisting brings forward an OroGet that is already running.
func showExisting(show bool) bool {
	if port != 17865 {
		return false
	}
	h := u32("FindWindowW", ws(className), 0)
	if h != 0 && show {
		var pid uint32
		u32("GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
		u32("AllowSetForegroundWindow", uintptr(pid))
		u32("PostMessageW", h, wmShow, 0, 0)
	}
	return h != 0
}

func fail(s string) { u32("MessageBoxW", 0, ws(s), ws("OroGet"), 0x30) }
