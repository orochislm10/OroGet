package main

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	app, ext := newKey(), newKey()
	pub := base64.StdEncoding.EncodeToString(ext.PublicKey().Bytes())
	msg := func(l *lock, at time.Time) []byte {
		return l.ask("t", []byte(`{"url":"x"}`), at)
	}
	l, err := openLock(app, pub, "add")
	if err != nil {
		t.Fatal(err)
	}
	if k, b, err := l.open(msg(l, time.Now())); err != nil || k != "t" || string(b) != `{"url":"x"}` {
		t.Fatal(k, string(b), err)
	}
	other, _ := openLock(newKey(), pub, "add")
	path, _ := openLock(app, pub, "act")
	for name, f := range map[string]func() error{
		"other key":  func() error { _, _, e := other.open(msg(l, time.Now())); return e },
		"other path": func() error { _, _, e := path.open(msg(l, time.Now())); return e },
		"old":        func() error { _, _, e := l.open(msg(l, time.Now().Add(-2*time.Minute))); return e },
		"changed":    func() error { b := msg(l, time.Now()); b[20] ^= 1; _, _, e := l.open(b); return e },
		"short":      func() error { _, _, e := l.open([]byte("x")); return e },
		"bad key":    func() error { _, e := openLock(app, "AAAA", "add"); return e },
	} {
		if f() == nil {
			t.Error("accepted:", name)
		}
	}
	if readKey(base64.StdEncoding.EncodeToString(app.Bytes())).Equal(app) != true || readKey("x") != nil {
		t.Error("key storage")
	}
}
