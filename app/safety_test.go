package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testApp(t *testing.T) {
	old, oldPort := app, port
	app = &App{dir: t.TempDir(), key: newKey(), token: randHex(24), quit: make(chan struct{})}
	app.set = Settings{Dir: t.TempDir(), Conns: 2, Active: 2, Proxy: "direct"}
	t.Cleanup(func() { app, port = old, oldPort })
}

func TestInside(t *testing.T) {
	for s, want := range map[string]bool{"127.0.0.1": true, "10.1.2.3": true, "192.168.1.1": true, "172.16.0.1": true, "169.254.169.254": true, "100.100.1.1": true, "0.0.0.0": true, "::1": true, "fe80::1": true, "fd00::1": true,
		"::ffff:127.0.0.1": true, "64:ff9b::c0a8:101": true, "224.0.0.1": true, "8.8.8.8": false, "198.18.0.5": false, "2606:4700::1111": false, "172.32.0.1": false} {
		if inside(netip.MustParseAddr(s)) != want {
			t.Error(s)
		}
	}
	for s, want := range map[string]bool{"localhost": true, "LOCALHOST.": true, "a.localhost": true, "router": true, "nas.lan": true, "127.1": true, "2130706433": true, "0x7f.1": true, "1.0x1": true, "192.168.1.1": true, "::1": true, "": true, "example.com": false, "8.8.8.8": false} {
		if localName(s) != want {
			t.Error("name", s)
		}
	}
}

// A redirect or playlist entry must not reach this PC, but a link that is itself local still works.
func TestGuard(t *testing.T) {
	testApp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/go" {
			http.Redirect(w, r, "/file", 302)
			return
		}
		if _, _, ok := r.BasicAuth(); ok {
			t.Error("password sent")
		}
		hits.Add(1)
		io.WriteString(w, "x")
	}))
	defer srv.Close()
	get := func(home string, auto bool, u string) error {
		r, err := (&Task{URL: home, Auto: auto, jar: makeJar(nil, true)}).get(context.Background(), u, "")
		if err == nil {
			r.Body.Close()
		}
		return err
	}
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	for _, u := range []string{srv.URL, "http://localhost:" + p, "http://[::1]:" + p, "http://user:pw@127.0.0.1:" + p, "http://2130706433:" + p, "http://127.1:" + p} {
		if err := get("https://example.com/a", false, u); !isFatal(err) {
			t.Error("reached", u, err)
		}
	}
	// the name is looked up only when connecting: the dialer must refuse as well
	if c, err := outside.DialContext(context.Background(), "tcp", srv.Listener.Addr().String()); err == nil {
		c.Close()
		t.Error("dialer connected")
	} else if !isFatal(err) {
		t.Error(err)
	}
	if hits.Load() != 0 {
		t.Fatal("requests arrived:", hits.Load())
	}
	// a real redirect from a public host, played by a stand-in
	c := (&Task{URL: "https://example.com/a", jar: makeJar(nil, true)}).client()
	c.Transport = hop{to: "http://admin:pw@" + srv.Listener.Addr().String() + "/", next: c.Transport}
	if _, err := c.Get("https://example.com/a"); !isFatal(err) || !strings.Contains(friendly(err), "OroGet") {
		t.Error("redirect", err)
	}
	for _, auto := range []bool{false, true} {
		if err := get(srv.URL+"/go", auto, srv.URL+"/go"); err != nil {
			t.Error("local link", err)
		}
	}
	if hits.Load() != 2 {
		t.Error("local link hits", hits.Load())
	}
}

type hop struct {
	to   string
	next http.RoundTripper
}

func (h hop) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "example.com" {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {h.to}}, Body: http.NoBody, Request: r}, nil
	}
	if r.URL.User != nil {
		return nil, io.ErrUnexpectedEOF
	}
	return h.next.RoundTrip(r)
}

func TestNames(t *testing.T) {
	for _, c := range [][4]string{ // name, content type, offered as, result
		{"Holiday.exe", "video/mp4", "video", "Holiday.exe.mp4"}, {"Holiday.url", "application/octet-stream", "video", "Holiday.url.mp4"}, {"x.lnk", "", "audio", "x.lnk.mp3"},
		{"clip.webm", "video/mp4", "video", "clip.webm"}, {"Title v2.0", "video/webm", "video", "Title v2.0.webm"}, {"Clip.MP4", "", "video", "Clip.MP4"}, {"a.exe", "image/png", "video", "a.exe.mp4"},
		{"photo.jpg.exe", "image/jpeg", "", "photo.jpg.exe.jpg"}, {"x.scr", "video/x-unknown", "", "x.scr.mp4"},
		{"setup.exe", "application/octet-stream", "", "setup.exe"}, {"a.zip", "application/zip", "", "a.zip"}, {"doc", "application/pdf", "", "doc.pdf"},
	} {
		if got := withExt(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%v -> %q", c, got)
		}
	}
	d := t.TempDir()
	exe, _ := os.Executable()
	for _, c := range [][3]string{{d, "a.LNK", "a.LNK.download"}, {d, "a.url", "a.url.download"}, {d, "a.scf", "a.scf.download"}, {d, "a.searchConnector-ms", "a.searchConnector-ms.download"}, {d, "Desktop.ini", "Desktop.ini.download"},
		{d, "a.{20D04FE0-3AEA-1069-A2D8-08002B30309D}", "a.{20D04FE0-3AEA-1069-A2D8-08002B30309D}.download"}, {d, "a.exe", "a.exe"}, {d, "a.mp4", "a.mp4"},
		{filepath.Dir(exe), "dwmapi.dll", "dwmapi.dll.download"}, {filepath.Dir(exe), "a.mp4", "a.mp4"}} {
		if got := harmless(c[0], c[1]); got != c[2] {
			t.Errorf("%v -> %q", c, got)
		}
	}
	if n := cleanName("holiday.mp4" + strings.Repeat("\u2800\u3164\u200b", 30) + ".scr"); n != "holiday.mp4_.scr" {
		t.Errorf("%q", n)
	}
	if n := shorten("Invoice 2026 a very long name indeed.pdf.scr", func(s string) bool { return len([]rune(s)) <= 20 }); len([]rune(n)) > 20 || !strings.HasSuffix(n, ".pdf.scr") {
		t.Errorf("%q", n)
	}
}

// The finished file keeps its bytes, gets the harmless name and carries the Windows mark.
func TestFinish(t *testing.T) {
	testApp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "[InternetShortcut]") }))
	defer srv.Close()
	k, err := app.add(context.Background(), &AddReq{URL: srv.URL + "/a.url"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		app.mu.Lock()
		s := k.Status
		app.mu.Unlock()
		if s == "done" || s == "error" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	app.mu.Lock()
	defer app.mu.Unlock()
	if b, _ := os.ReadFile(k.Out); k.Status != "done" || k.Name != "a.url.download" || string(b) != "[InternetShortcut]" || !marked(k.Out) {
		t.Fatal(k.Status, k.Err, k.Name, marked(k.Out))
	}
}

func TestAPI(t *testing.T) {
	testApp(t)
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = app.server()
	srv.Start()
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ = strconv.Atoi(u.Port())
	post := func(p, body string, hdr ...string) (int, string) {
		r, _ := http.NewRequest("POST", srv.URL+p, strings.NewReader(body))
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Body.Close()
		b, _ := io.ReadAll(a.Body)
		return a.StatusCode, string(b)
	}
	if c, b := post("/pair", "", "Origin", "chrome-extension://"+extensionID); c != 200 || !strings.Contains(b, app.token) {
		t.Error("own user must pair", c, b)
	}
	k := []string{"X-OroGet-Token", app.token}
	dir := app.set.Dir
	if c, _ := post("/api/settings", `{"dir":"C:\\Windows\\Temp\\x"}`, k...); c != 400 || app.set.Dir != dir {
		t.Error("folder changed over HTTP", c)
	}
	if c, b := post("/api/settings", `{"active":4}`, k...); c != 200 || app.set.Active != 4 {
		t.Error("other settings", c, b)
	}
	for _, do := range []string{"open", "show"} {
		if c, _ := post("/api/act", `{"id":"x","do":"`+do+`"}`, k...); c != 400 {
			t.Error(do, c)
		}
	}
	if c, _ := post("/api/add", `{"url":"http://127.0.0.1:1/x","name":"version.dll","capture":true}`, k...); c != 400 {
		t.Error("program captured", c)
	}
	// a connection that is not known to be the user's own gets nothing
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", home()+"pair", nil)
	r.Header.Set("Origin", "chrome-extension://"+extensionID)
	if app.handler().ServeHTTP(w, r); w.Code != 403 || strings.Contains(w.Body.String(), app.token) {
		t.Error("stranger", w.Code)
	}
	// the request that asks an older version to stop: locked, and really understood
	q := quitRequest(app.token, app.key)
	body, _ := io.ReadAll(q.Body)
	if q.Header.Get("X-OroGet-Token") != "" || bytes.Contains(body, []byte(app.token)) {
		t.Error("token in the open")
	}
	l, _ := openLock(app.key, q.Header.Get("X-OroGet-Key"), "quit")
	if tok, _, err := l.open(body); err != nil || tok != app.token {
		t.Error("quit", err)
	}
	if _, err := base64.StdEncoding.DecodeString(q.Header.Get("X-OroGet-Key")); err != nil {
		t.Error(err)
	}
}
