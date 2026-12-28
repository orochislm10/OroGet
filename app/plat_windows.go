package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func hidden(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00004000} // no window, below-normal priority
	return c
}

func openFile(p string) { exec.Command("explorer.exe", p).Start() }
func showFile(p string) {
	c := exec.Command("explorer.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + p + `"`}
	c.Start()
}
func ffmpegName() string { return "ffmpeg.exe" }

// markWeb keeps the Windows "came from the internet" mark, so SmartScreen and antivirus still check the file.
func markWeb(p string) {
	os.WriteFile(p+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}

// freeSpace gives the free bytes on the drive of a folder, -1 when Windows does not tell.
func freeSpace(dir string) int64 {
	var n int64
	if call(kernel32, "GetDiskFreeSpaceExW", uintptr(unsafe.Pointer(wstr(dir))), uintptr(unsafe.Pointer(&n)), 0, 0) == 0 {
		return -1
	}
	return n
}

func marked(p string) bool { return exists(p + ":Zone.Identifier") }

func regVal(name string) (uint32, []byte) {
	var h syscall.Handle
	k, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Internet Settings`)
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, k, 0, syscall.KEY_READ, &h) != nil {
		return 0, nil
	}
	defer syscall.RegCloseKey(h)
	n, _ := syscall.UTF16PtrFromString(name)
	var typ uint32
	buf := make([]byte, 4096)
	l := uint32(len(buf))
	if syscall.RegQueryValueEx(h, n, nil, &typ, &buf[0], &l) != nil {
		return 0, nil
	}
	return typ, buf[:l]
}

// systemProxy reads the Windows proxy setting (what Chrome uses). PAC scripts are not supported.
func systemProxy() string {
	_, e := regVal("ProxyEnable")
	if len(e) < 4 || e[0] == 0 {
		return ""
	}
	_, b := regVal("ProxyServer")
	if len(b) < 2 {
		return ""
	}
	s := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
	if strings.Contains(s, "=") {
		m := map[string]string{}
		for _, p := range strings.Split(s, ";") {
			if k, v, ok := strings.Cut(p, "="); ok {
				m[k] = v
			}
		}
		if m["https"] != "" {
			s = m["https"]
		} else if m["http"] != "" {
			s = m["http"]
		} else if m["socks"] != "" {
			return "socks5://" + m["socks"]
		} else {
			return ""
		}
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	return s
}

// killTree also ends the child processes: yt-dlp.exe starts a second copy of itself.
func killTree(c *exec.Cmd) error {
	return hidden(exec.Command("taskkill.exe", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))).Run()
}

const runKey, runName = `Software\Microsoft\Windows\CurrentVersion\Run`, "OroGet"

func runValue() string {
	exe, _ := os.Executable()
	return `"` + exe + `" -background`
}

// autostart reports whether OroGet starts with Windows; setAutostart changes it. Only the user's own Run key is touched.
func autostart() bool {
	var h syscall.Handle
	k, _ := syscall.UTF16PtrFromString(runKey)
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, k, 0, syscall.KEY_READ, &h) != nil {
		return false
	}
	defer syscall.RegCloseKey(h)
	n, _ := syscall.UTF16PtrFromString(runName)
	return syscall.RegQueryValueEx(h, n, nil, nil, nil, nil) == nil
}

func setAutostart(on bool) error {
	adv := syscall.NewLazyDLL("advapi32.dll")
	k, _ := syscall.UTF16PtrFromString(runKey)
	n, _ := syscall.UTF16PtrFromString(runName)
	var r uintptr
	if on {
		v, err := syscall.UTF16FromString(runValue())
		if err != nil {
			return err
		}
		r, _, _ = adv.NewProc("RegSetKeyValueW").Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(n)), 1, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
	} else if autostart() {
		r, _, _ = adv.NewProc("RegDeleteKeyValueW").Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(n)))
	}
	if r != 0 || autostart() != on {
		return fatal("改唔到開機自動開，可能俾防毒軟件攔咗")
	}
	return nil
}

// systemLang follows the display language of Windows.
func systemLang() string {
	id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	switch {
	case id == 0x0c04 || id == 0x1404: // Hong Kong, Macau
		return "yue"
	case id == 0x0404:
		return "zh-Hant"
	case id&0x3ff == 4:
		return "zh-Hans"
	}
	return "en"
}

// systemDark tells whether Windows shows apps in dark colours.
func systemDark() bool {
	var k syscall.Handle
	path, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, syscall.KEY_READ, &k) != nil {
		return false
	}
	defer syscall.RegCloseKey(k)
	name, _ := syscall.UTF16PtrFromString("AppsUseLightTheme")
	var b [4]byte
	n := uint32(4)
	return syscall.RegQueryValueEx(k, name, nil, nil, &b[0], &n) == nil && b[0] == 0
}
