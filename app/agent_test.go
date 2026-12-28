package main

import (
	"context"
	"strings"
	"testing"
)

func TestUserAgent(t *testing.T) {
	old := app.set
	defer func() { app.set = old }()
	for _, c := range [][3]string{{"", "", "Chrome/159"}, {"", "Browser/1", "Browser/1"}, {"firefox", "Browser/1", "Firefox/162"}, {"My Tool/2.0", "Browser/1", "My Tool/2.0"}} {
		app.set.UA = c[0]
		r, err := (&Task{UA: c[1]}).req(context.Background(), "https://example.com/a", "")
		if err != nil || !strings.Contains(r.UserAgent(), c[2]) {
			t.Errorf("%v: %v %v", c, r, err)
		}
	}
	for _, s := range []string{"a\r\nCookie: x", "瀏覽器", strings.Repeat("a", 501)} {
		if _, err := checkAgent(s); err == nil {
			t.Errorf("accepted %.20q", s)
		}
	}
	for _, a := range agents {
		if _, err := checkAgent(a[2]); err != nil {
			t.Error(a[0], err)
		}
	}
}
