package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"
)

// Pictures: the cover of a video that is being chosen, and the normal Windows thumbnail of finished files.

type pic struct {
	img  uintptr // GDI+ bitmap cut to the wanted size
	w, h int32
}

type picJob struct {
	key, path, link string
	w, h            int32
}

var picJobs = make(chan picJob, 64)

func (w *win) picture(key, path, link string, ww, hh int32) uintptr {
	if p, ok := w.pics[key]; ok && (p.w == ww || p.img == 0) {
		return p.img
	}
	if old := w.pics[key]; old.img != 0 {
		call(gdip, "GdipDisposeImage", old.img)
	}
	w.pics[key] = pic{w: ww, h: hh}
	select {
	case picJobs <- picJob{key, path, link, ww, hh}:
	default:
		delete(w.pics, key)
	}
	return 0
}

func (w *win) dropPics(keep func(string) bool) {
	for k, p := range w.pics {
		if !keep(k) {
			if p.img != 0 {
				call(gdip, "GdipDisposeImage", p.img)
			}
			delete(w.pics, k)
		}
	}
}

func picWorker() {
	runtime.LockOSThread()
	call(ole32, "CoInitializeEx", 0, 2)
	for j := range picJobs {
		var src, bmp uintptr
		if j.link != "" {
			if f := fetchPic(j.link); f != "" {
				call(gdip, "GdipCreateBitmapFromFile", uintptr(unsafe.Pointer(wstr(f))), uintptr(unsafe.Pointer(&src)))
			}
		} else if bmp = shellThumb(j.path, max(j.w, j.h)*2); bmp != 0 {
			call(gdip, "GdipCreateBitmapFromHBITMAP", bmp, 0, uintptr(unsafe.Pointer(&src)))
		}
		if src == 0 {
			continue
		}
		img := cover(src, j.w, j.h)
		call(gdip, "GdipDisposeImage", src)
		if bmp != 0 {
			call(gdi32, "DeleteObject", bmp)
		}
		w.post(func() {
			w.pics[j.key] = pic{img, j.w, j.h}
			w.redraw()
		})
	}
}

// cover scales a picture to fill w x h and cuts off the rest.
func cover(src uintptr, w, h int32) uintptr {
	var sw, sh uint32
	call(gdip, "GdipGetImageWidth", src, uintptr(unsafe.Pointer(&sw)))
	call(gdip, "GdipGetImageHeight", src, uintptr(unsafe.Pointer(&sh)))
	if sw == 0 || sh == 0 {
		return 0
	}
	cw, ch := int32(sw), int32(sh)
	if cw*h > ch*w {
		cw = ch * w / h
	} else {
		ch = cw * h / w
	}
	var dst, g uintptr
	call(gdip, "GdipCreateBitmapFromScan0", uintptr(w), uintptr(h), 0, 0x26200A, 0, uintptr(unsafe.Pointer(&dst)))
	call(gdip, "GdipGetImageGraphicsContext", dst, uintptr(unsafe.Pointer(&g)))
	call(gdip, "GdipSetInterpolationMode", g, 7)
	call(gdip, "GdipSetPixelOffsetMode", g, 2)
	call(gdip, "GdipDrawImageRectRectI", g, src, 0, 0, uintptr(w), uintptr(h), uintptr((int32(sw)-cw)/2), uintptr((int32(sh)-ch)/2), uintptr(cw), uintptr(ch), 2, 0, 0, 0)
	call(gdip, "GdipDeleteGraphics", g)
	return dst
}

func shellThumb(path string, size int32) uintptr {
	iid := [16]byte{0x79, 0x8B, 0xC1, 0xBC, 0x16, 0xBA, 0x2F, 0x44, 0x80, 0xC4, 0x8A, 0x59, 0xC3, 0x0C, 0x46, 0x3B}
	var f, bmp uintptr
	if r := call(shell32, "SHCreateItemFromParsingName", uintptr(unsafe.Pointer(wstr(path))), 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&f))); int32(r) < 0 || f == 0 {
		return 0
	}
	defer comCall(f, 2)
	if int32(comCall(f, 3, uintptr(uint32(size))|uintptr(uint32(size))<<32, 8, uintptr(unsafe.Pointer(&bmp)))) < 0 {
		return 0
	}
	return bmp
}

func fetchPic(link string) string {
	c, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	q, err := http.NewRequestWithContext(c, "GET", link, nil)
	if err != nil {
		return ""
	}
	q.Header.Set("User-Agent", "Mozilla/5.0")
	r, err := (&http.Client{Transport: guard{home: q.URL.Hostname(), auto: true}}).Do(q)
	if err != nil {
		return ""
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	f := filepath.Join(app.dir, "cover.jpg")
	if err != nil || r.StatusCode != 200 || os.WriteFile(f+".new", b, 0o600) != nil {
		return ""
	}
	n := filepath.Join(app.dir, "cover-"+time.Now().Format("150405.000")+".jpg")
	if os.Rename(f+".new", n) != nil {
		return ""
	}
	time.AfterFunc(20*time.Second, func() { os.Remove(n) }) // GDI+ keeps the file open until the picture is cut
	return n
}
