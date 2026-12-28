package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Hostile playlists end with an error, quickly and without eating the memory.
func TestHostilePlaylists(t *testing.T) {
	long := "https://a.b/" + strings.Repeat("d", 15000) + "/"
	set := func(rep string) string {
		return `<MPD mediaPresentationDuration="PT99999S"><Period><AdaptationSet mimeType="video/mp4">` + rep + `</AdaptationSet></Period></MPD>`
	}
	reps := strings.Repeat(`<Representation id="1" bandwidth="1"/>`, 90)
	for name, f := range map[string]func() error{
		"hls lines": func() error { _, e := hlsSegs("#EXTM3U\n"+strings.Repeat("a\n", 3000000), "https://a.b/c"); return e },
		"hls address": func() error {
			_, e := hlsSegs("#EXTM3U\n"+strings.Repeat("a\n", 45000)+"#EXT-X-ENDLIST", long)
			return e
		},
		"dash id": func() error {
			_, e := dashVariants(set(`<SegmentTemplate media="`+strings.Repeat("$RepresentationID$", 30)+`" duration="9"/><Representation id="`+strings.Repeat("i", 500000)+`"/>`), "https://a.b/c")
			return e
		},
		"dash marks": func() error {
			_, e := dashVariants(set(`<SegmentTemplate media="`+strings.Repeat("$RepresentationID$", 600)+`" duration="9"/><Representation id="iiiiiiiiiiii"/>`), "https://a.b/c")
			return e
		},
		"dash list": func() error {
			_, e := dashVariants(set(`<SegmentList>`+strings.Repeat(`<SegmentURL/>`, 60000)+`</SegmentList>`+reps), "https://a.b/c")
			return e
		},
		"dash total": func() error {
			_, e := dashVariants(set(`<SegmentTemplate media="$Number$" duration="2"/>`+reps), long)
			return e
		},
	} {
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		at := time.Now()
		err := f()
		runtime.ReadMemStats(&b)
		if !isFatal(err) || time.Since(at) > 5*time.Second || b.TotalAlloc-a.TotalAlloc > 1500<<20 {
			t.Error(name, err, time.Since(at), (b.TotalAlloc-a.TotalAlloc)>>20, "MB")
		}
	}
	if s, err := hlsSegs("#EXTM3U\n"+strings.Repeat("#EXTINF:4,\nseg.ts?token=abc\n", 20000)+"#EXT-X-ENDLIST", "https://a.b/c"); err != nil || len(s) != 20000 {
		t.Error("an ordinary 22 hour playlist", len(s), err)
	}
	if v, err := dashVariants(set(`<SegmentTemplate media="$RepresentationID$/$Number%05d$.m4s" duration="4"/>`+strings.Repeat(`<Representation id="v1" bandwidth="1"/>`, 12)), "https://a.b/c"); err != nil || len(v) != 12 || v[0].segs[1].URL != "https://a.b/v1/00002.m4s" {
		t.Error("an ordinary MPD", err)
	}
}

func TestReferer(t *testing.T) {
	k := &Task{URL: "https://a.com/v.m3u8", Referer: "https://a.com/watch?id=secret"}
	for u, want := range map[string]string{"https://a.com/seg": k.Referer, "https://cdn.net/seg": "https://a.com/", "http://cdn.net/seg": "", "http://a.com/x": ""} {
		p, _ := url.Parse(u)
		if got := k.refererFor(p); got != want {
			t.Errorf("%s -> %q", u, got)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Ref", r.Referer()) }))
	defer srv.Close()
	k = &Task{URL: "http://localhost/a", Referer: "http://localhost/watch?id=secret", jar: makeJar(nil, true)}
	c := k.client()
	c.Transport = first{srv.URL}
	q, _ := http.NewRequest("GET", k.URL, nil)
	q.Header.Set("Referer", k.Referer)
	if r, err := c.Do(q); err != nil || r.Header.Get("X-Ref") != "http://localhost/" {
		t.Error("after a redirect:", err, r.Header.Get("X-Ref"))
	}
}

type first struct{ to string }

func (f first) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "localhost" {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {f.to}}, Body: http.NoBody, Request: r}, nil
	}
	return http.DefaultTransport.RoundTrip(r)
}

func TestPrivate(t *testing.T) {
	testApp(t)
	old := filepath.Join(t.TempDir(), "a [x]") // brackets were a trap for the old search
	work := filepath.Join(old, ".oroget", privateID+"1")
	os.MkdirAll(work, 0o755)
	os.WriteFile(filepath.Join(work, "data.part"), []byte("x"), 0o644)
	app.tasks = []*Task{{ID: privateID + "1", Name: "secret title", URL: "https://secret.example/", Dir: old, Status: "running", private: true}}
	app.save()
	b, _ := os.ReadFile(filepath.Join(app.dir, "state.json"))
	if strings.Contains(string(b), "secret") {
		t.Error("private download on disk")
	}
	was := map[string]string{privateID + "1": "running"}
	app.tasks[0].Status = "done"
	if n, _ := app.changed(was); len(n) != 1 || strings.Contains(n[0], "secret") {
		t.Error("notification", n)
	}
	app.tasks = nil
	next := &App{dir: app.dir}
	next.load() // as after a crash
	if exists(filepath.Join(old, ".oroget")) || len(next.sweep) != 0 {
		t.Error("not cleaned", next.sweep)
	}
}

func TestCookiesStaySafe(t *testing.T) {
	c := []Cookie{{Name: "s", Value: "1", Domain: "a.com", Path: "/"}}
	plain, _ := url.Parse("http://a.com/")
	if len(makeJar(c, true).Cookies(plain)) != 0 || len(makeJar(c, false).Cookies(plain)) != 1 {
		t.Error("plain http")
	}
	if freeSpace(t.TempDir()) == 0 {
		t.Error("free space")
	}
}

func TestPingIsHidden(t *testing.T) {
	testApp(t)
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = app.server()
	srv.Start()
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	old := port
	defer func() { port = old }()
	port = 0
	for _, c := range u.Port() {
		port = port*10 + int(c-'0')
	}
	for _, h := range [][2]string{{"Origin", "https://evil.example"}, {"Sec-Fetch-Site", "cross-site"}, {"Origin", "null"}, {"", ""}} {
		r, _ := http.NewRequest("GET", srv.URL+"/ping", nil)
		if h[0] != "" {
			r.Header.Set(h[0], h[1])
		}
		a, err := http.DefaultClient.Do(r)
		if (err == nil) != (h[0] == "") {
			t.Error(h, err)
		}
		if err == nil {
			a.Body.Close()
		}
	}
}
