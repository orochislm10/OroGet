package main

import (
	"sync"
	"syscall"
	"unsafe"
)

// Thin layer over the Windows API: only what the window needs.

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	gdip     = syscall.NewLazyDLL("gdiplus.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	uxtheme  = syscall.NewLazyDLL("uxtheme.dll")
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")
	procs    sync.Map
)

// Windows would look for a library beside OroGet.exe first. From here on only its own folder counts, also for what those libraries load themselves.
func init() {
	if call(kernel32, "SetDefaultDllDirectories", 0x800) == 0 {
		panic("SetDefaultDllDirectories")
	}
}

// call runs a function of a system library.
// uintptrescapes keeps the memory behind pointer arguments in place until the call returns.
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, a ...uintptr) uintptr {
	p, ok := procs.Load(name)
	if !ok {
		p, _ = procs.LoadOrStore(name, d.NewProc(name))
	}
	r, _, _ := p.(*syscall.LazyProc).Call(a...)
	return r
}

//go:uintptrescapes
func u32(name string, a ...uintptr) uintptr { return call(user32, name, a...) }

//go:uintptrescapes
func gdi(name string, a ...uintptr) uintptr { return call(gdi32, name, a...) }

func wstr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("?")
	}
	return p
}

// ws passes a text to one call, on the window thread. The last ones are kept, so the garbage collector cannot take a text Windows still reads.
func ws(s string) uintptr {
	p := wstr(s)
	kept[keptN%len(kept)] = p
	keptN++
	return uintptr(unsafe.Pointer(p))
}

var (
	kept  [64]*uint16
	keptN int
)

type point struct{ x, y int32 }
type rect struct{ l, t, r, b int32 }

func (r rect) w() int32            { return r.r - r.l }
func (r rect) h() int32            { return r.b - r.t }
func (r rect) has(x, y int32) bool { return x >= r.l && x < r.r && y >= r.t && y < r.b }

type msgT struct {
	hwnd    uintptr
	msg     uint32
	wp, lp  uintptr
	time    uint32
	pt      point
	private uint32
}
type wndClass struct {
	size, style               uint32
	proc                      uintptr
	clsExtra, wndExtra        int32
	inst, icon, cursor, brush uintptr
	menu, name                *uint16
	smallIcon                 uintptr
}
type paintStruct struct {
	hdc       uintptr
	erase     int32
	r         rect
	rest, inc int32
	reserved  [32]byte
}
type notifyIcon struct {
	size             uint32
	hwnd             uintptr
	id, flags, msg   uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             [16]byte
	balloonIcon      uintptr
}
type scrollInfo struct {
	size, mask    uint32
	min, max      int32
	page          uint32
	pos, trackPos int32
}
type toolInfo struct {
	size, flags uint32
	hwnd, id    uintptr
	r           rect
	inst        uintptr
	text        *uint16
	param       uintptr
	reserved    uintptr
}

func copyText(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	n := copy(dst[:len(dst)-1], u)
	dst[n] = 0
}

func windowText(h uintptr) string {
	n := u32("GetWindowTextLengthW", h)
	b := make([]uint16, n+1)
	u32("GetWindowTextW", h, uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}

func clipboardText(owner uintptr) string {
	if u32("OpenClipboard", owner) == 0 {
		return ""
	}
	defer u32("CloseClipboard")
	h := u32("GetClipboardData", 13)
	if h == 0 {
		return ""
	}
	p := call(kernel32, "GlobalLock", h)
	if p == 0 {
		return ""
	}
	defer call(kernel32, "GlobalUnlock", h)
	n := min(call(kernel32, "GlobalSize", h)/2, 1<<20)
	b := make([]uint16, n)
	if n > 0 {
		call(kernel32, "RtlMoveMemory", uintptr(unsafe.Pointer(&b[0])), p, n*2)
	}
	return syscall.UTF16ToString(b)
}

// comCall calls method i of a COM object.
//
//go:uintptrescapes
func comCall(obj uintptr, i int, a ...uintptr) uintptr {
	var vt, fn uintptr
	call(kernel32, "RtlMoveMemory", uintptr(unsafe.Pointer(&vt)), obj, 8)
	call(kernel32, "RtlMoveMemory", uintptr(unsafe.Pointer(&fn)), vt+uintptr(i)*8, 8)
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, a...)...)
	return r
}

// pickFolder shows the normal Windows folder chooser.
func pickFolder(owner uintptr) string {
	clsid := [16]byte{0x9C, 0x5A, 0x1C, 0xDC, 0x8A, 0xE8, 0xDE, 0x4D, 0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}
	iid := [16]byte{0x88, 0x72, 0x7C, 0xD5, 0xAD, 0xD4, 0x68, 0x47, 0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}
	var d, item, name uintptr
	if r := call(ole32, "CoCreateInstance", uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&d))); int32(r) < 0 || d == 0 {
		return ""
	}
	defer comCall(d, 2)
	comCall(d, 9, 0x20|0x40|0x800) // folders, real paths, must exist
	comCall(d, 17, ws(tr("揀儲存位置")))
	if int32(comCall(d, 3, owner)) != 0 || int32(comCall(d, 20, uintptr(unsafe.Pointer(&item)))) < 0 {
		return ""
	}
	defer comCall(item, 2)
	if int32(comCall(item, 5, 0x80058000, uintptr(unsafe.Pointer(&name)))) < 0 {
		return ""
	}
	defer call(ole32, "CoTaskMemFree", name)
	n := call(kernel32, "lstrlenW", name)
	b := make([]uint16, n+1)
	call(kernel32, "RtlMoveMemory", uintptr(unsafe.Pointer(&b[0])), name, n*2)
	return syscall.UTF16ToString(b)
}
