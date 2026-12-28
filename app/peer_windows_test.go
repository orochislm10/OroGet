package main

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestSameUser(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	c, err := dialOwn(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal("own program refused:", err)
	}
	defer c.Close()
	s, _ := ln.Accept()
	defer s.Close()
	if !sameUser(s.RemoteAddr(), s.LocalAddr()) {
		t.Error("own program refused by the server")
	}
	if sameUser(s.RemoteAddr(), &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}) {
		t.Error("unknown connection accepted")
	}
	seen := 0
	for _, p := range []string{"135", "445", "139", "5985"} { // Windows services, which run under other accounts
		x, err := net.DialTimeout("tcp", "127.0.0.1:"+p, time.Second)
		if err != nil {
			continue
		}
		x.Close()
		seen++
		if x, err := dialOwn(context.Background(), "tcp", "127.0.0.1:"+p); err == nil {
			x.Close()
			t.Error("a service of another account was accepted on port", p)
		}
	}
	if seen == 0 {
		t.Skip("no Windows service to try")
	}
	t.Log("services refused:", seen)
}

// The libraries that are not protected by Windows itself must come from System32.
func TestLibraries(t *testing.T) {
	for _, d := range []*syscall.LazyDLL{dwmapi, uxtheme, iphlpapi, gdip, comctl32} {
		if err := d.Load(); err != nil {
			t.Error(d.Name, err)
			continue
		}
		b := make([]uint16, 300)
		call(kernel32, "GetModuleFileNameW", d.Handle(), uintptr(unsafe.Pointer(&b[0])), 300)
		p := strings.ToLower(syscall.UTF16ToString(b))
		if !strings.HasPrefix(p, `c:\windows\system32\`) && !strings.HasPrefix(p, `c:\windows\winsxs\`) {
			t.Error(p)
		}
		t.Log(filepath.Clean(p))
	}
}
