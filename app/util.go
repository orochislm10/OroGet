package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func randHex(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

var badChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f\x7f\x{200e}\x{200f}\x{202a}-\x{202e}\x{2066}-\x{2069}\x{ad}\x{61c}\x{115f}\x{1160}\x{180e}\x{200b}\x{2060}-\x{2064}\x{2800}\x{3164}\x{feff}\x{ffa0}\x{e0000}-\x{e007f}]+`)
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d|conin\$|conout\$)$`)

// cleanName turns untrusted text into a safe single file name.
func cleanName(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = badChars.ReplaceAllString(s, "_")
	s = strings.Trim(strings.Join(strings.Fields(s), " "), " .")
	ext := path.Ext(s)
	if len(ext) > 12 || strings.Contains(ext, " ") {
		ext = ""
	}
	base := strings.TrimSuffix(s, ext)
	for utf8.RuneCountInString(base) > 120 {
		_, n := utf8.DecodeLastRuneInString(base)
		base = base[:len(base)-n]
	}
	base = strings.TrimRight(base, " .")
	stem, _, _ := strings.Cut(base, ".")
	if base == "" || reserved.MatchString(strings.TrimSpace(stem)) {
		base = "_" + base
	}
	return base + ext
}

func nameFromResponse(resp *http.Response, raw string) string {
	if _, p, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && p["filename"] != "" {
		return p["filename"]
	}
	u := resp.Request.URL
	if u == nil {
		u, _ = url.Parse(raw)
	}
	n := path.Base(u.Path)
	if n == "/" || n == "." || n == "" {
		n = "download"
	}
	return n
}

var mimeExt = map[string]string{
	"video/mp4": ".mp4", "video/webm": ".webm", "video/x-flv": ".flv", "video/quicktime": ".mov", "video/x-matroska": ".mkv",
	"audio/mpeg": ".mp3", "audio/mp4": ".m4a", "audio/x-m4a": ".m4a", "audio/aac": ".aac", "audio/ogg": ".ogg", "audio/flac": ".flac", "audio/wav": ".wav", "audio/webm": ".weba",
	"application/pdf": ".pdf", "application/zip": ".zip", "image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif",
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func freePath(dir, name string) string {
	p := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	for i := 1; exists(p); i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
	}
	return p
}

// ---- cookies: kept in memory only, never saved to disk ----

type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Secure   bool   `json:"secure"`
	HostOnly bool   `json:"hostOnly"`
}

// makeJar: safe means the link is https, then no cookie ever goes out over plain http.
func makeJar(cs []Cookie, safe bool) http.CookieJar {
	jar, _ := cookiejar.New(nil)
	for _, c := range cs {
		host := strings.TrimPrefix(c.Domain, ".")
		if host == "" {
			continue
		}
		hc := &http.Cookie{Name: c.Name, Value: c.Value, Path: c.Path, Secure: c.Secure || safe}
		if !c.HostOnly {
			hc.Domain = host
		}
		jar.SetCookies(&url.URL{Scheme: "https", Host: host, Path: "/"}, []*http.Cookie{hc})
	}
	return jar
}

// ---- global speed limit ----

type limiter struct {
	mu   sync.Mutex
	rate int64 // bytes/s, 0 = off
	next time.Time
}

func (l *limiter) set(r int64) { l.mu.Lock(); l.rate = r; l.next = time.Time{}; l.mu.Unlock() }
func (l *limiter) wait(n int)  { time.Sleep(l.reserve(n)) }

// reserve books n bytes and tells how long to wait for them.
func (l *limiter) reserve(n int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rate <= 0 {
		return 0
	}
	now := time.Now()
	if l.next.Before(now) {
		l.next = now
	}
	d := l.next.Sub(now)
	l.next = l.next.Add(time.Duration(float64(n) / float64(l.rate) * 1e9))
	return max(d, 0)
}
