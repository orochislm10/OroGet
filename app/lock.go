package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// The extension locks what it sends with OroGet's public key, which it remembers from the first pairing.
// A program that takes the port while OroGet is closed can neither read a login nor give a valid answer.

func newKey() *ecdh.PrivateKey {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}

func readKey(s string) *ecdh.PrivateKey {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	k, err := ecdh.P256().NewPrivateKey(b)
	if err != nil {
		return nil
	}
	return k
}

type lock struct {
	gcm  cipher.AEAD
	path string
}

func openLock(k *ecdh.PrivateKey, pub64, path string) (*lock, error) {
	raw, err := base64.StdEncoding.DecodeString(pub64)
	if err != nil {
		return nil, err
	}
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, err
	}
	shared, err := k.ECDH(pub)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, b := range [][]byte{[]byte("OroGet lock 1"), shared, raw, k.PublicKey().Bytes()} {
		h.Write(b)
	}
	c, err := aes.NewCipher(h.Sum(nil))
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(c)
	return &lock{g, path}, err
}

// open gives the token and the body. A message is only good for a minute, so an old one cannot be sent again later.
func (l *lock) open(b []byte) (string, []byte, error) {
	n := l.gcm.NonceSize()
	if len(b) < n {
		return "", nil, errors.New("short")
	}
	p, err := l.gcm.Open(nil, b[:n], b[n:], []byte("ask "+l.path))
	if err != nil {
		return "", nil, err
	}
	var q struct {
		Token string
		At    int64
		Body  json.RawMessage
	}
	if err := json.Unmarshal(p, &q); err != nil {
		return "", nil, err
	}
	if d := time.Since(time.UnixMilli(q.At)); d > time.Minute || d < -time.Minute {
		return "", nil, errors.New("old")
	}
	return q.Token, q.Body, nil
}

// ask locks a request the way the extension does.
func (l *lock) ask(token string, body json.RawMessage, at time.Time) []byte {
	b, _ := json.Marshal(map[string]any{"token": token, "at": at.UnixMilli(), "body": body})
	iv := make([]byte, l.gcm.NonceSize())
	rand.Read(iv)
	return l.gcm.Seal(iv, iv, b, []byte("ask "+l.path))
}

func (l *lock) seal(status int, b []byte) []byte {
	iv := make([]byte, l.gcm.NonceSize())
	rand.Read(iv)
	return l.gcm.Seal(iv, iv, b, fmt.Appendf(nil, "answer %d %s", status, l.path))
}
