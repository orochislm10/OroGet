package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

// Layout and painting of the main window: sidebar, link box, speed panel, quality card, list and settings page.

var (
	cBg, cCard, cSoft, cHover, cPill, cInk, cDim, cLine, cAc, cBad, cOn uint32
	contrast, dark                                                      bool
	tints                                                               map[string][2]uint32 // file kind -> tile, icon
)

func setColours() {
	var hc struct {
		size, flags uint32
		name        uintptr
	}
	hc.size = uint32(unsafe.Sizeof(hc))
	u32("SystemParametersInfoW", 0x42, uintptr(hc.size), uintptr(unsafe.Pointer(&hc)), 0)
	theme := app.set.Theme
	dark = theme == "dark" || (theme == "" && systemDark())
	set := func(p []*uint32, v ...uint32) {
		for i := range p {
			*p[i] = rgb(v[i])
		}
	}
	all := []*uint32{&cBg, &cCard, &cSoft, &cHover, &cPill, &cInk, &cDim, &cLine, &cAc, &cBad, &cOn}
	if dark {
		set(all, 0x0f141d, 0x171e2b, 0x212b3c, 0x2b384e, 0x34435e, 0xe8edf6, 0x9ba8bd, 0x263145, 0x7db1ff, 0xff8f82, 0xffffff)
		tints = map[string][2]uint32{"video": {0x18305a, 0x7db1ff}, "audio": {0x33264a, 0xc3a3f5}, "image": {0x42321a, 0xf0b95c}, "zip": {0x40291f, 0xf0a07c}, "app": {0x12383c, 0x63cfd0}, "file": {0x283142, 0xaab7cb}}
	} else {
		set(all, 0xf1f5fc, 0xffffff, 0xecf2fb, 0xdde8f8, 0xffffff, 0x131c2d, 0x536074, 0xdfe7f3, 0x1d5fd6, 0xb3362b, 0xffffff)
		tints = map[string][2]uint32{"video": {0xd9e7fd, 0x1d5fd6}, "audio": {0xeae0fb, 0x6b3fb5}, "image": {0xfcebcb, 0x8f5b00}, "zip": {0xfbe1d6, 0xa3431b}, "app": {0xd3f0f0, 0x0b6a70}, "file": {0xe4eaf3, 0x48566c}}
	}
	if contrast = hc.flags&1 != 0; contrast {
		sys := func(i uintptr) uint32 { return uint32(u32("GetSysColor", i)) }
		cBg, cCard, cSoft, cHover, cPill, cInk, cDim, cLine = sys(5), sys(5), sys(5), sys(13), sys(13), sys(8), sys(8), sys(17)
		cAc, cOn, cBad = sys(13), sys(14), sys(8)
	}
	if w.h != 0 {
		on := uint32(0)
		name := "Explorer"
		if dark && !contrast {
			on, name = 1, "DarkMode_Explorer"
		}
		call(dwmapi, "DwmSetWindowAttribute", w.h, 20, uintptr(unsafe.Pointer(&on)), 4)
		bar := cBg // Windows 11 gives the title bar the colour of the window
		if contrast {
			bar = 0xffffffff
		}
		call(dwmapi, "DwmSetWindowAttribute", w.h, 35, uintptr(unsafe.Pointer(&bar)), 4)
		call(uxtheme, "SetWindowTheme", w.h, ws(name), 0)
	}
}

// ---- small parts ----

func (c *canvas) image(img uintptr, r rect, rad int32) {
	var brush, path uintptr
	call(gdip, "GdipCreateTexture", img, 4, uintptr(unsafe.Pointer(&brush)))
	if brush == 0 {
		return
	}
	call(gdip, "GdipTranslateTextureTransform", brush, f32(float32(r.l)), f32(float32(r.t)), 0)
	path = roundPath(r, rad)
	call(gdip, "GdipFillPath", c.g, brush, path)
	call(gdip, "GdipDeletePath", path)
	call(gdip, "GdipDeleteBrush", brush)
}

// blue fills a rounded box with the OroGet gradient; white text on it always has enough contrast.
func (c *canvas) blue(r rect, rad int32, hot bool) {
	from, to := uint32(0x2a6fe6), uint32(0x1a50c4)
	if hot {
		from, to = 0x205fd0, 0x133f9f
	}
	c.shade(r, rad, 0xff000000|from, 0xff000000|to, 1)
}

// shade fills with a gradient of two ARGB colours: how 0 across, 1 down, 2 slanted.
func (c *canvas) shade(r rect, rad int32, from, to uint32, how uintptr) {
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	if contrast {
		c.round(r, rad, cAc, false)
		return
	}
	brush := shadeBrush(r, from, to, how)
	path := roundPath(r, rad)
	call(gdip, "GdipFillPath", c.g, brush, path)
	call(gdip, "GdipDeletePath", path)
	call(gdip, "GdipDeleteBrush", brush)
}

func shadeBrush(r rect, from, to uint32, how uintptr) (brush uintptr) {
	box := rect{r.l - 1, r.t - 1, r.w() + 2, r.h() + 2} // x, y, width, height; a little larger, or the edge repeats
	call(gdip, "GdipCreateLineBrushFromRectI", uintptr(unsafe.Pointer(&box)), uintptr(from), uintptr(to), how, 0, uintptr(unsafe.Pointer(&brush)))
	return
}

// card is the white box that holds a group.
func (w *win) card(c *canvas, r rect) {
	c.round(r, w.px(12), cCard, false)
	col := cLine
	if contrast {
		col = cInk
	}
	c.round(r, w.px(12), col, true)
}

// over gives the text colour on a hovered place.
func over(on bool, col uint32) uint32 {
	if on && contrast {
		return cOn
	} else if on {
		return cInk
	}
	return col
}

// chip draws a small button and returns its right edge.
func (w *win) chip(c *canvas, x, y int32, s, id string, do func()) int32 {
	p, f := w.px, w.font(14, false, face())
	n, _ := c.measure(s, f, 0)
	r := rect{x, y, x + n + p(26), y + p(34)}
	h := w.add(r, id, "", true, do)
	bg, ink := cSoft, over(h, cInk)
	if h {
		bg = cHover
	}
	c.round(r, p(9), bg, false)
	if contrast {
		c.round(r, p(9), cInk, true)
	}
	c.text(s, r, f, ink, center)
	w.ring(c, r, id, p(9))
	return r.r
}

func (w *win) link(c *canvas, right, y int32, s, id, tip string, do func()) int32 {
	p, f := w.px, w.font(14, false, face())
	n, _ := c.measure(s, f, 0)
	r := rect{right - n - p(20), y, right, y + p(32)}
	h := w.add(r, id, tip, true, do)
	if h {
		c.round(r, p(9), cHover, false)
	}
	c.text(s, r, f, over(h, cDim), center)
	w.ring(c, r, id, p(9))
	return r.l - p(4)
}

// ---- the window ----

// clipList keeps GDI+ drawing inside the part that scrolls.
func (w *win) clipList(c *canvas) {
	r := w.listBox
	call(gdip, "GdipSetClipRectI", c.g, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 0)
}

func (w *win) draw(c *canvas, size rect) {
	c.fill(size, cBg)
	gdi("SetBkMode", c.dc, 1)
	w.hots = w.hots[:0]
	p, fc := w.px, face()
	small := w.font(13, false, fc)
	act, fin := app.rows()

	side := p(188)
	if size.w() < p(720) {
		side = p(60)
	}
	w.drawSide(c, rect{0, 0, side, size.b}, act, fin)
	L, R := side+p(24), size.r-p(24)
	if size.w() < p(560) {
		L, R = side+p(14), size.r-p(14)
	}

	top, msgH := p(20)+p(48), int32(0)
	if w.page == "set" {
		top = p(54)
	}
	if w.msg != "" {
		_, msgH = c.measure(w.msg, small, R-L)
		msgH += p(8)
	}
	w.listTop = top + msgH + p(10)

	call(gdi32, "IntersectClipRect", c.dc, uintptr(side), uintptr(w.listTop), uintptr(size.r), uintptr(size.b))
	w.listBox = rect{side, w.listTop, size.r, size.b}
	w.clipList(c)
	y := w.listTop - w.scroll
	w.proxyAt, w.agentAt = rect{}, rect{}
	if w.page == "set" {
		y = w.drawSettings(c, L, min(R, L+p(760)), y)
	} else {
		y = w.drawMain(c, L, R, y, size.b, act, fin)
	}
	w.content = y + w.scroll - w.listTop + p(16)
	gdi("SelectClipRgn", c.dc, 0)
	call(gdip, "GdipResetClip", c.g)

	place := func(h uintptr, r rect) {
		if r.w() <= 0 {
			u32("ShowWindow", h, 0)
			return
		}
		u32("SetWindowPos", h, 0, uintptr(r.l), uintptr(r.t), uintptr(r.w()), uintptr(r.h()), 0x54)
	}
	_, eh := c.measure("Ay", w.font(16, false, fc), 0)
	inside := func(r rect) rect { return rect{r.l + p(14), r.t + (r.h()-eh)/2, r.r - p(14), r.t + (r.h()+eh)/2} }
	if w.page == "set" {
		c.text(tr("設定"), rect{L, p(16), R, p(54)}, w.font(22, true, fc), cInk, left)
		place(w.edit, rect{})
	} else {
		label, f := tr("下載"), w.font(15, true, fc)
		n, _ := c.measure(label, f, 0)
		box := rect{L, p(20), R, top}
		w.card(c, box)
		btn := rect{box.r - n - p(45), box.t + p(5), box.r - p(5), box.b - p(5)}
		c.blue(btn, p(9), w.add(btn, "go", "", false, w.submit))
		c.text(label, btn, f, cOn, center)
		w.ring(c, btn, "go", p(9))
		w.glyph(c, "link", rect{box.l + p(6), box.t, box.l + p(42), box.b}, 16, cDim)
		er := inside(rect{box.l + p(28), box.t, btn.l, box.b})
		place(w.edit, er)
	}
	if w.proxyAt.w() > 0 && w.proxyAt.t >= w.listTop {
		place(w.pedit, inside(w.proxyAt))
	} else {
		place(w.pedit, rect{})
	}
	if w.agentAt.w() > 0 && w.agentAt.t >= w.listTop {
		place(w.uedit, inside(w.agentAt))
	} else {
		place(w.uedit, rect{})
	}
	if w.msg != "" {
		c.text(w.msg, rect{L + p(4), top + p(8), R, top + p(8) + msgH}, small, cBad, wrap)
	}
}

func (w *win) shown(r row) bool {
	switch w.page {
	case "act":
		return r.status != "done"
	case "fin":
		return r.status == "done"
	case "video", "audio":
		return r.icon == w.page
	case "file":
		return r.icon != "video" && r.icon != "audio"
	}
	return true
}

func (w *win) drawSide(c *canvas, s rect, act, fin []row) {
	p, fc := w.px, face()
	if contrast {
		c.fill(rect{s.r - 1, 0, s.r, s.b}, cLine)
	}
	wide := s.w() > p(100)
	in := p(12)
	ic := p(28)
	u32("DrawIconEx", c.dc, uintptr(in+p(4)), uintptr(p(20)), w.icon, uintptr(ic), uintptr(ic), 0, 0, 3)
	if wide {
		c.text("OroGet", rect{in + ic + p(14), p(20), s.r, p(20) + ic}, w.font(17, true, "Segoe UI"), cInk, left)
	}
	n := map[string]int{"": len(act) + len(fin), "act": len(act), "fin": len(fin)}
	for _, r := range append(append([]row{}, act...), fin...) {
		if r.icon == "video" || r.icon == "audio" {
			n[r.icon]++
		} else {
			n["file"]++
		}
	}
	item := func(y int32, page, icon, text string) {
		r := rect{in, y, s.r - in, y + p(38)}
		tip := ""
		if !wide {
			tip = text
		}
		h, on := w.add(r, "nav"+page, tip, false, func() { w.open(page) }), w.page == page
		col, f := cDim, w.font(14, false, fc)
		if on {
			col, f = cAc, w.font(14, true, fc)
			if contrast {
				c.round(r, p(10), cHover, false)
				col = cOn
			} else {
				w.card(c, r)
				c.round(rect{r.l, r.t + p(11), r.l + p(3), r.b - p(11)}, p(2), cAc, false)
			}
		} else if h {
			c.round(r, p(10), cHover, false)
		}
		w.glyph(c, icon, rect{r.l, r.t, r.l + p(36), r.b}, 16, col)
		if wide {
			ink := cInk
			if (on || h) && contrast {
				ink = cOn
			}
			c.text(text, rect{r.l + p(40), r.t, r.r - p(34), r.b}, f, ink, left)
			if n[page] > 0 {
				c.text(fmt.Sprint(n[page]), rect{r.l, r.t, r.r - p(12), r.b}, w.font(12, false, "Segoe UI"), col, right)
			}
		} else if page == "act" && n[page] > 0 {
			c.round(rect{r.r - p(11), r.t + p(5), r.r - p(3), r.t + p(13)}, p(4), cAc, false)
		}
		w.ring(c, r, "nav"+page, p(10))
	}
	y := p(70)
	for _, i := range [][3]string{{"", "all", tr("全部")}, {"act", "down", tr("下載中")}, {"fin", "done", tr("已完成")}, {}, {"video", "video", tr("影片")}, {"audio", "audio", tr("音樂")}, {"file", "file", tr("檔案")}} {
		if i[1] == "" {
			c.fill(rect{in + p(8), y + p(7), s.r - in - p(8), y + p(8)}, cLine)
			y += p(16)
			continue
		}
		item(y, i[0], i[1], i[2])
		y += p(42)
	}
	item(s.b-p(52), "set", "gear", tr("設定"))
	if wide && s.b > y+p(120) && w.diskAll > 0 {
		b := s.b - p(76)
		c.text(fmt.Sprintf(tr("磁碟剩返 %s"), bytesText(w.diskFree)), rect{in + p(10), b - p(28), s.r - in, b - p(6)}, w.font(12, false, fc), cDim, left)
		bar := rect{in + p(10), b, s.r - in - p(10), b + p(5)}
		c.round(bar, p(3), cLine, false)
		used := bar
		used.r = bar.l + int32(int64(bar.w())*(w.diskAll-w.diskFree)/w.diskAll)
		col := cDim
		if w.diskFree < 5<<30 {
			col = cBad
		}
		c.round(used, p(3), col, false)
	}
}

func (w *win) drawMain(c *canvas, L, R, y, bottom int32, act, fin []row) int32 {
	p, fc := w.px, face()
	if w.pick != nil {
		y = w.drawChoice(c, L, R, y) + p(10)
	}
	running, paused := 0, 0
	var a, f []row
	for _, r := range act {
		if r.status == "paused" || r.status == "error" {
			paused++
		} else {
			running++
		}
		if w.shown(r) {
			a = append(a, r)
		}
	}
	for _, r := range fin {
		if w.shown(r) {
			f = append(f, r)
		}
	}
	if running > 0 {
		y = w.drawSpeed(c, L, R, y, running) + p(6)
	}
	if len(a)+len(f) == 0 && w.pick == nil {
		m := max(y, w.listTop) + (bottom-max(y, w.listTop))*2/5
		t := rect{(L+R)/2 - p(38), m - p(104), (L+R)/2 + p(38), m - p(28)}
		if !contrast {
			c.round(rect{t.l - p(14), t.t - p(14), t.r + p(14), t.b + p(14)}, p(34), cHover, false)
		}
		c.blue(t, p(22), false)
		w.glyph(c, "down", t, 34, cOn)
		m += p(6)
		c.text(tr("未有下載"), rect{L, m, R, m + p(30)}, w.font(19, true, fc), cInk, center)
		c.text(tr("複製條連結，喺呢度撳 Ctrl + V 就會開始"), rect{L, m + p(34), R, m + p(58)}, w.font(14, false, fc), cDim, center)
		return y
	}
	head := func(s string) { c.text(s, rect{L, y + p(8), R, y + p(40)}, w.font(15, true, fc), cInk, left) }
	if len(a) > 0 {
		s := tr("未完成")
		if running > 0 {
			s = tr("下載中")
		}
		head(s)
		x := R
		if paused > 0 {
			x = w.link(c, x, y+p(8), tr("全部繼續"), "resumeall", "", func() { w.actAll("resume") })
		}
		if running > 0 {
			w.link(c, x, y+p(8), tr("全部暫停"), "pauseall", "", func() { w.actAll("pause") })
		}
		y = w.drawRows(c, a, L, R, y+p(46), bottom) + p(8)
	}
	if len(f) > 0 {
		head(tr("已完成"))
		w.link(c, R, y+p(8), tr("清空清單"), "clear", tr("只清走清單，檔案會保留"), func() { w.act("", "clear") })
		y = w.drawRows(c, f, L, R, y+p(46), bottom)
	}
	return y
}

// drawSpeed shows the total speed now and its last minute.
func (w *win) drawSpeed(c *canvas, L, R, y int32, running int) int32 {
	p, fc := w.px, face()
	r := rect{L, y, R, y + p(100)}
	ink, dim := uint32(0xffffff), rgb(0xd6e4ff)
	if contrast {
		w.card(c, r)
		ink, dim = cInk, cDim
	} else {
		c.shade(r, p(16), 0xff123a96, 0xff2f74ee, 0)
	}
	now, top := int64(0), int64(1)
	if n := len(w.speeds); n > 0 {
		now = w.speeds[n-1]
	}
	for _, v := range w.speeds {
		top = max(top, v)
	}
	g := rect{L + p(210), y + p(18), R, y + p(100)}
	if n := int32(len(w.speeds)); n > 1 && g.w() > p(60) {
		const all = speedKeep - 1
		pt := make([]point, 0, n)
		for i, v := range w.speeds {
			pt = append(pt, point{g.r - g.w()*(n-1-int32(i))/all, g.b - p(14) - int32(int64(g.h()-p(14))*v/top)})
		}
		col := uint32(0xffffff)
		if contrast {
			col = rgb(cAc)
		}
		var line, area, pen uintptr
		call(gdip, "GdipCreatePath", 0, uintptr(unsafe.Pointer(&line)))
		call(gdip, "GdipAddPathCurve2I", line, uintptr(unsafe.Pointer(&pt[0])), uintptr(n), f32(.35))
		call(gdip, "GdipClonePath", line, uintptr(unsafe.Pointer(&area)))
		call(gdip, "GdipAddPathLineI", area, uintptr(g.r), uintptr(g.b), uintptr(pt[0].x), uintptr(g.b))
		call(gdip, "GdipClosePathFigure", area)
		clip := roundPath(r, p(16)) // keeps the graph inside the round corner
		call(gdip, "GdipSetClipPath", c.g, clip, 1)
		brush := shadeBrush(g, 0x66000000|col, 0x05000000|col, 1)
		call(gdip, "GdipFillPath", c.g, brush, area)
		call(gdip, "GdipCreatePen1", uintptr(0xff000000|col), f32(float32(p(2))), 2, uintptr(unsafe.Pointer(&pen)))
		call(gdip, "GdipDrawPath", c.g, pen, line)
		call(gdip, "GdipDeletePen", pen)
		call(gdip, "GdipDeleteBrush", brush)
		w.clipList(c)
		for _, x := range []uintptr{line, area, clip} {
			call(gdip, "GdipDeletePath", x)
		}
	}
	c.text(bytesText(now)+"/s", rect{L + p(20), y + p(18), g.l, y + p(58)}, w.font(30, true, "Segoe UI"), ink, left)
	c.text(fmt.Sprintf(tr("%d 個下載緊"), running), rect{L + p(20), y + p(58), g.l, y + p(82)}, w.font(14, false, fc), dim, left)
	return r.b
}

func (w *win) drawChoice(c *canvas, L, R, y int32) int32 {
	p, fc, k := w.px, face(), w.pick
	bold, small, body := w.font(16, true, fc), w.font(13, false, fc), w.font(14, true, fc)
	in, tl, cw, ch := p(16), L+p(16), int32(0), int32(0)
	if k.cover != "" && R-L > p(420) {
		cw, ch = p(176), p(99)
		tl += cw + p(16)
	}
	_, th := c.measure(k.title, bold, R-in-p(40)-tl)
	th = min(th, p(46))
	for pass := 0; pass < 2; pass++ { // the first pass finds the height for the background
		yy := y + p(16)
		if pass == 1 {
			c.text(k.title, rect{tl, yy, R - in - p(40), yy + th}, bold, cInk, wrap|0x8000)
			c.text(k.sub, rect{tl, yy + th + p(4), R - in, yy + th + p(24)}, small, cDim, left)
			w.iconButton(c, R-p(46), y+p(10), "x", "nopick", tr("取消"), true, func() { w.look++; w.pick = nil })
			if cw > 0 {
				t := rect{L + in, yy, L + in + cw, yy + ch}
				if img := w.picture("cover "+k.url, "", k.cover, cw, ch); img != 0 {
					c.image(img, t, p(10))
				} else {
					c.round(t, p(10), cLine, false)
					w.glyph(c, "video", t, 24, cDim)
				}
			}
		}
		yy += max(ch, th+p(24))
		for _, g := range []struct{ id, name string }{{"video", tr("影片")}, {"audio", tr("音訊")}} {
			n := 0
			for _, v := range k.vs {
				if v.Group == g.id {
					n++
				}
			}
			if n == 0 {
				continue
			}
			yy += p(14)
			if pass == 1 {
				c.text(g.name, rect{L + in, yy, R - in, yy + p(20)}, small, cDim, left)
			}
			yy += p(24)
			gap := p(8)
			cols := max((R-L-2*in+gap)/(p(112)+gap), 1)
			tw, i := (R-L-2*in+gap)/cols-gap, int32(0)
			for j, v := range k.vs {
				if v.Group != g.id {
					continue
				}
				if pass == 1 {
					x, ty, id := L+in+(i%cols)*(tw+gap), yy+(i/cols)*p(60), "v"+fmt.Sprint(j)
					r := rect{x, ty, x + tw, ty + p(52)}
					ink, dim := cInk, cDim
					if w.add(r, id, "", true, func() { w.take(k, v) }) {
						ink, dim = cOn, cOn
						c.blue(r, p(10), false)
					} else {
						c.round(r, p(10), cSoft, false)
					}
					if contrast {
						c.round(r, p(10), cInk, true)
					}
					s, sz := v.Label, ""
					if s == "" {
						s = tr("下載")
					}
					if v.Size > 0 {
						sz = tr("約 ") + bytesText(v.Size)
					}
					if sz == "" {
						c.text(s, r, body, ink, center)
					} else {
						c.text(s, rect{r.l, r.t + p(6), r.r, r.t + p(28)}, body, ink, center)
						c.text(sz, rect{r.l, r.t + p(27), r.r, r.b - p(5)}, w.font(12, false, fc), dim, center)
					}
					w.ring(c, r, id, p(10))
				}
				i++
			}
			yy += (i+cols-1)/cols*p(60) - p(8)
		}
		yy += p(16)
		if pass == 1 {
			return yy
		}
		w.card(c, rect{L, y, R, yy})
	}
	return y
}

func (w *win) drawRows(c *canvas, rows []row, L, R, y, bottom int32) int32 {
	p, fc := w.px, face()
	name, small := w.font(15, true, fc), w.font(13, false, fc)
	w.card(c, rect{L, y, R, y + p(74)*int32(len(rows))})
	L, R = L+p(14), R-p(10)
	for i, r := range rows {
		h := p(74)
		if y+h < w.listTop || y > bottom { // not visible
			y += h
			continue
		}
		// picture or coloured tile
		x, tw := L, p(48)
		if (r.icon == "video" || r.icon == "image") && R-L > p(480) {
			tw = p(80)
		}
		t := rect{x, y + p(13), x + tw, y + p(13) + p(48)}
		tint := tints[r.icon]
		img := uintptr(0)
		if r.private { // Windows keeps the small pictures it makes
		} else if r.status == "done" && !r.missing && (r.icon == "video" || r.icon == "image") {
			img = w.picture("file "+r.out, r.out, "", tw, p(48))
		} else if r.status != "done" && r.cover != "" {
			img = w.picture("cover "+r.cover, "", r.cover, tw, p(48))
		}
		if img != 0 {
			c.image(img, t, p(9))
		} else if contrast {
			c.round(t, p(9), cInk, true)
			w.glyph(c, r.icon, t, 20, cInk)
		} else {
			c.round(t, p(9), rgb(tint[0]), false)
			w.glyph(c, r.icon, t, 20, rgb(tint[1]))
		}
		x += tw + p(14)

		by, bx := y+(h-p(36))/2, R-p(36)
		id := r.id
		tip := tr("取消下載")
		if r.status == "done" {
			tip = tr("由清單移除（檔案會保留）")
		}
		if w.armed == id {
			s := tr("刪除？")
			n, _ := c.measure(s, name, 0)
			bx = R - n - p(20)
			b := rect{bx, by, R, by + p(36)}
			w.add(b, id+"x", "", true, func() { w.armed = ""; w.act(id, "remove") })
			c.round(b, p(9), cSoft, false)
			c.text(s, b, name, cBad, center)
			w.ring(c, b, id+"x", p(9))
		} else {
			w.iconButton(c, bx, by, "x", id+"x", tip, true, func() {
				if r.status == "done" {
					w.act(id, "remove")
				} else { // an unfinished file needs a second press
					w.armed, w.armedAt = id, time.Now()
				}
			})
		}
		icon, tip2, do := "", "", ""
		switch r.status {
		case "done":
			if !r.missing {
				icon, tip2, do = "folder", tr("喺資料夾顯示"), "show"
			}
		case "paused":
			icon, tip2, do = "play", tr("繼續"), "resume"
		case "error":
			icon, tip2, do = "retry", tr("再試"), "resume"
		default:
			icon, tip2, do = "pause", tr("暫停"), "pause"
		}
		end := bx - p(14)
		if icon != "" {
			w.iconButton(c, bx-p(38), by, icon, id+"a", tip2, true, func() { w.act(id, do) })
			end -= p(38)
		}
		ty := y + p(15)
		if r.bar {
			ty = y + p(8)
		}
		nr, col := rect{x, ty, end, ty + p(23)}, cInk
		shown := shorten(r.name, func(s string) bool { n, _ := c.measure(s, name, 0); return n <= nr.w() })
		if r.status == "done" && !r.missing {
			n, _ := c.measure(shown, name, 0)
			hr := nr
			hr.r = min(hr.r, x+n)
			w.add(t, id+"t", tr("開啟"), true, func() { w.act(id, "open") })
			if w.add(hr, id+"n", tr("開啟"), true, func() { w.act(id, "open") }) && !contrast {
				col = cAc
			}
			w.ring(c, hr, id+"n", p(4))
		}
		c.text(shown, nr, name, col, left)
		ty += p(24)
		if r.bar {
			w.drawBar(c, rect{x, ty + p(4), end, ty + p(10)}, r)
			ty += p(14)
		}
		rw := int32(0)
		if r.right != "" {
			rw, _ = c.measure(r.right, small, 0)
			c.text(r.right, rect{end - rw - 2, ty, end, ty + p(20)}, small, cDim, right)
			rw += p(12)
		}
		if col = cDim; r.bad {
			col = cBad
		}
		c.text(r.left, rect{x, ty, end - rw, ty + p(20)}, small, col, left)
		y += h
		if i < len(rows)-1 {
			c.fill(rect{x, y - 1, R - p(4), y}, cLine)
		}
	}
	return y
}

// drawBar shows every part of the file with its own fill.
func (w *win) drawBar(c *canvas, r rect, d row) {
	n := int32(len(d.cells))
	gap := w.px(2)
	if n < 2 || r.w() < n*gap*2 {
		gap = 0
	}
	col := cAc
	if d.muted {
		col = cDim
	}
	if n == 1 {
		c.round(r, r.h()/2, cLine, false)
		if x := r.w() * int32(d.cells[0]) / 100; x > 0 {
			f := rect{r.l, r.t, r.l + max(x, r.h()), r.b}
			if d.muted {
				c.round(f, r.h()/2, col, false)
			} else {
				c.shade(f, r.h()/2, 0xff1d5fd6, 0xff4aa8ff, 0)
			}
		}
		return
	}
	for i := int32(0); i < n; i++ {
		a, b := r.l+(r.w()+gap)*i/n, r.l+(r.w()+gap)*(i+1)/n-gap
		c.fill(rect{a, r.t, b, r.b}, cLine)
		c.fill(rect{a, r.t, a + (b-a)*int32(d.cells[i])/100, r.b}, col)
	}
}

// ---- settings page: every change applies at once ----

func (w *win) change(f func(*Settings), auto *bool) {
	app.mu.Lock()
	n := app.set
	app.mu.Unlock()
	f(&n)
	if _, err := app.change(n, auto); err != nil {
		w.msg = friendly(err)
	} else {
		w.msg = ""
	}
	w.dropFonts()
	w.style()
	setColours()
	w.disk()
	w.redraw()
}

type option struct {
	text, id string
	on       bool
	do       func()
}

// setting is one line of the settings page: name and hint on the left, choices on the right, or below when they do not fit.
type setting struct {
	name, hint string
	opts       []option
	box        func(r rect) // extra line below, p(34) high
	toggle     *option
	button     *option
	note       string
}

func (w *win) drawGroup(c *canvas, L, R, y int32, title string, l []setting) int32 {
	p, fc := w.px, face()
	bold, body, small := w.font(14, true, fc), w.font(14, false, fc), w.font(13, false, fc)
	c.text(title, rect{L + p(2), y + p(14), R, y + p(38)}, w.font(15, true, fc), cInk, left)
	y += p(44)
	in, pad := p(16), p(12)
	inner := R - L - 2*in
	top := y
	for pass := 0; pass < 2; pass++ { // the first pass finds the height for the card
		y = top
		for i, s := range l {
			nw, _ := c.measure(s.name, bold, 0)
			var ow int32
			widths := make([]int32, len(s.opts))
			for j, o := range s.opts {
				n, _ := c.measure(o.text, bold, 0)
				widths[j] = n + p(24)
				ow += widths[j]
			}
			side := int32(0) // space taken on the right
			if len(s.opts) > 0 {
				side = ow + p(6)
			}
			if s.toggle != nil {
				side = p(44)
			}
			if s.button != nil {
				n, _ := c.measure(s.button.text, body, 0)
				side = n + p(26)
			}
			beside := nw+side+p(24) <= inner
			tw := inner
			if beside && side > 0 {
				tw -= side + p(20)
			}
			th := p(22)
			hh := int32(0)
			if s.hint != "" {
				_, hh = c.measure(s.hint, small, tw)
				th += hh + p(2)
			}
			line := max(th, p(34))
			yy := y + pad
			if pass == 1 {
				ty := yy + (line-th)/2
				if !beside {
					ty = yy
				}
				c.text(s.name, rect{L + in, ty, L + in + tw, ty + p(22)}, bold, cInk, left)
				if hh > 0 {
					c.text(s.hint, rect{L + in, ty + p(24), L + in + tw, ty + p(24) + hh}, small, cDim, wrap)
				}
			}
			ox, oy, ob := R-in-side, yy+(line-p(34))/2, int32(0)
			if !beside {
				line = th + p(8)
				ox, oy = L+in, yy+line
			}
			if n := len(s.opts); n > 0 {
				rows := int32(1)
				wide := side
				if !beside && side > inner { // several lines of choices
					wide = inner
					for j, x := 0, int32(0); j < n; j++ {
						if x > 0 && x+widths[j] > inner-p(6) {
							x, rows = 0, rows+1
						}
						x += widths[j]
					}
				}
				ob = oy + rows*p(30) + p(4)
				if pass == 1 {
					box := rect{ox, oy, ox + wide, ob}
					c.round(box, p(9), cSoft, false)
					if contrast {
						c.round(box, p(9), cInk, true)
					}
					x, ly := box.l+p(3), box.t+p(2)
					for j, o := range s.opts {
						if x > box.l+p(3) && x+widths[j] > box.r-p(2) {
							x, ly = box.l+p(3), ly+p(30)
						}
						r := rect{x, ly, x + widths[j], ly + p(30)}
						h, f, ink := w.add(r, o.id, "", true, o.do), body, cInk
						q := rect{r.l, r.t + p(1), r.r, r.b - p(1)}
						if o.on {
							f, ink = bold, cAc
							c.round(q, p(7), cPill, false)
							if contrast {
								ink = cOn
							} else {
								c.round(q, p(7), cLine, true)
							}
						} else if h {
							c.round(q, p(7), cHover, false)
							ink = over(true, ink)
						}
						c.text(o.text, r, f, ink, center)
						w.ring(c, q, o.id, p(7))
						x = r.r
					}
				}
			}
			if o := s.toggle; o != nil {
				ob = oy + p(34)
				if pass == 1 {
					w.add(rect{L + p(6), y + p(4), R - p(6), yy + line + pad - p(4)}, o.id, "", true, o.do)
					k := rect{ox, oy + p(5), ox + p(44), oy + p(29)}
					kx := k.l + p(3)
					if o.on {
						kx = k.r - p(21)
						c.blue(k, p(12), false)
					} else {
						c.round(k, p(12), cDim, false)
					}
					c.round(rect{kx, k.t + p(3), kx + p(18), k.t + p(21)}, p(9), cCard, false)
					w.ring(c, rect{L + p(6), y + p(4), R - p(6), yy + line + pad - p(4)}, o.id, p(9))
				}
			}
			if o := s.button; o != nil {
				ob = oy + p(34)
				if pass == 1 {
					w.chip(c, ox, oy, o.text, o.id, o.do)
				}
			}
			y = max(yy+line, ob)
			if s.box != nil {
				y += p(8)
				if pass == 1 {
					s.box(rect{L + in, y, R - in, y + p(34)})
				}
				y += p(34)
			}
			if s.note != "" {
				_, h := c.measure(s.note, small, inner)
				y += p(8)
				if pass == 1 {
					c.text(s.note, rect{L + in, y, R - in, y + h}, small, cDim, wrap)
				}
				y += h
			}
			y += pad
			if pass == 1 && i < len(l)-1 {
				c.fill(rect{L + in, y - 1, R - in, y}, cLine)
			}
		}
		if pass == 0 {
			w.card(c, rect{L, top, R, y})
		}
	}
	return y
}

func (w *win) drawSettings(c *canvas, L, R, y int32) int32 {
	p, fc := w.px, face()
	app.mu.Lock()
	s := app.set
	app.mu.Unlock()
	numbers := func(id string, now int, l []int, name func(int) string, set func(*Settings, int)) (o []option) {
		found := false
		for _, n := range l {
			found = found || n == now
		}
		if !found {
			l = append([]int{now}, l...)
		}
		for _, n := range l {
			o = append(o, option{name(n), fmt.Sprint(id, n), n == now, func() { w.change(func(s *Settings) { set(s, n) }, nil) }})
		}
		return
	}
	num := func(n int) string { return fmt.Sprint(n) }
	// a text box with a button behind it; the real box is placed over it later
	typed := func(at *rect, id string, save func()) func(rect) {
		return func(r rect) {
			t := tr("套用")
			n, _ := c.measure(t, w.font(14, false, fc), 0)
			*at = rect{r.l, r.t, r.r - n - p(34), r.b}
			c.round(*at, p(9), cSoft, false)
			if contrast {
				c.round(*at, p(9), cInk, true)
			}
			w.chip(c, at.r+p(8), r.t, t, id, save)
		}
	}

	var langs, themes []option
	for _, l := range [][2]string{{"", tr("跟 Windows")}, {"yue", "廣東話"}, {"zh-Hant", "繁體中文"}, {"zh-Hans", "简体中文"}, {"en", "English"}} {
		langs = append(langs, option{l[1], "lang" + l[0], s.Lang == l[0], func() { w.change(func(s *Settings) { s.Lang = l[0] }, nil) }})
	}
	for _, l := range [][2]string{{"", tr("跟 Windows")}, {"light", tr("淺色")}, {"dark", tr("深色")}} {
		themes = append(themes, option{l[1], "theme" + l[0], s.Theme == l[0], func() { w.change(func(s *Settings) { s.Theme = l[0] }, nil) }})
	}
	y = w.drawGroup(c, L, R, y-p(8), tr("一般"), []setting{
		{name: tr("語言"), opts: langs},
		{name: tr("外觀"), opts: themes},
		{name: tr("開機自動開"), toggle: &option{"", "auto", w.auto, func() { on := !w.auto; w.change(func(*Settings) {}, &on); w.auto = autostart() }}},
	})

	y = w.drawGroup(c, L, R, y+p(6), tr("下載"), []setting{
		{name: tr("儲存位置"), hint: s.Dir, button: &option{tr("揀…"), "dir", false, func() {
			if d := pickFolder(w.h); d != "" {
				w.change(func(s *Settings) { s.Dir = d }, nil)
			}
		}}},
		{name: tr("每個檔案用幾多線程"), hint: tr("一般 8 條就夠。太多可能會俾網站封。"), opts: numbers("conns", s.Conns, []int{1, 4, 8, 16, 32}, num, func(s *Settings, n int) { s.Conns = n })},
		{name: tr("同時下載幾多個"), opts: numbers("active", s.Active, []int{1, 2, 3, 5, 10}, num, func(s *Settings, n int) { s.Active = n })},
		{name: tr("限速"), opts: numbers("limit", int(s.Limit), []int{0, 1024, 2048, 5120, 10240, 20480}, func(n int) string {
			if n == 0 {
				return tr("唔限")
			}
			return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1024), "0"), ".") + " MB/s"
		}, func(s *Settings, n int) { s.Limit = int64(n) })},
	})

	own := w.ownProxy || (s.Proxy != "" && s.Proxy != "direct")
	proxy := setting{name: tr("代理"), opts: []option{
		{tr("跟 Windows"), "proxy", !own && s.Proxy == "", func() { w.ownProxy = false; w.change(func(s *Settings) { s.Proxy = "" }, nil) }},
		{tr("唔用代理"), "proxyno", !own && s.Proxy == "direct", func() { w.ownProxy = false; w.change(func(s *Settings) { s.Proxy = "direct" }, nil) }},
		{tr("自己填"), "proxyown", own, func() {
			w.ownProxy = true
			if s.Proxy != "direct" {
				u32("SetWindowTextW", w.pedit, ws(s.Proxy))
			}
		}}}}
	if own {
		proxy.box = typed(&w.proxyAt, "proxyset", w.saveProxy)
	}
	mine := w.ownAgent || !agentKey(s.UA)
	set := func(k string) func() {
		return func() { w.ownAgent = false; w.change(func(s *Settings) { s.UA = k }, nil) }
	}
	agent := setting{name: "User-Agent", hint: tr("下載時同網站講你用邊個瀏覽器。平時用自動就得；有啲網站認住瀏覽器先畀下載，先至要轉。YouTube 同 Bilibili 唔受影響。"),
		opts: []option{{tr("自動"), "ua", !mine && s.UA == "", set("")}}}
	for _, a := range agents {
		agent.opts = append(agent.opts, option{a[1], "ua" + a[0], !mine && s.UA == a[0], set(a[0])})
	}
	agent.opts = append(agent.opts, option{tr("自己填"), "uaown", mine, func() {
		if !mine {
			u32("SetWindowTextW", w.uedit, ws(userAgent(s.UA, ""))) // a starting point to change
		}
		w.ownAgent = true
	}})
	if mine {
		agent.box = typed(&w.agentAt, "uaset", w.saveAgent)
	} else if s.UA != "" {
		agent.note = userAgent(s.UA, "")
	}
	y = w.drawGroup(c, L, R, y+p(6), tr("網絡"), []setting{proxy, agent})

	y = w.drawGroup(c, L, R, y+p(6), "OroGet "+version, []setting{
		{name: tr("影片網站元件"), hint: tr("YouTube 或者 Bilibili 突然下載唔到，先試更新。"), button: &option{tr("更新"), "upd", false, w.update}, note: w.updMsg},
		{name: tr("結束 OroGet"), button: &option{tr("結束"), "quit", false, w.quit}},
	})
	return y + p(8)
}

func (w *win) saveProxy() {
	t := strings.TrimSpace(windowText(w.pedit))
	w.change(func(s *Settings) { s.Proxy = t }, nil)
	w.ownProxy = w.msg != ""
}

func (w *win) saveAgent() {
	t := windowText(w.uedit)
	w.change(func(s *Settings) { s.UA = t }, nil)
	w.ownAgent = w.msg != ""
}

func (w *win) update() {
	if w.busy {
		return
	}
	w.busy, w.updMsg = true, tr("更新緊…")
	go func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		v, err := ytUpdate(c)
		w.post(func() {
			if w.busy, w.updMsg = false, ""; err != nil {
				w.msg = friendly(err)
			} else {
				w.updMsg = fmt.Sprintf(tr("而家係最新版：%s"), v)
			}
			w.redraw()
		})
	}()
}

// open changes the page of the sidebar.
func (w *win) open(page string) {
	w.page, w.scroll, w.msg, w.ownProxy, w.ownAgent, w.updMsg = page, 0, "", false, false, ""
	if page == "set" {
		w.auto = autostart()
		app.mu.Lock()
		t, ua := app.set.Proxy, app.set.UA
		app.mu.Unlock()
		if !agentKey(ua) {
			u32("SetWindowTextW", w.uedit, ws(ua))
		}
		if t != "direct" {
			u32("SetWindowTextW", w.pedit, ws(t))
		}
	}
	w.redraw()
}

func (w *win) actAll(do string) {
	act, _ := app.rows()
	go func() {
		for i := len(act) - 1; i >= 0; i-- { // oldest first
			app.act(act[i].id, do)
		}
		w.post(func() { w.sig = ""; w.refresh() })
	}()
}

// disk notes how full the download drive is.
func (w *win) disk() {
	app.mu.Lock()
	d := filepath.VolumeName(app.set.Dir) + "\\"
	app.mu.Unlock()
	w.diskAt, w.diskFree, w.diskAll = time.Now(), 0, 0
	call(kernel32, "GetDiskFreeSpaceExW", ws(d), uintptr(unsafe.Pointer(&w.diskFree)), uintptr(unsafe.Pointer(&w.diskAll)), 0)
}
