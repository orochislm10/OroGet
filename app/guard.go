package main

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// A website may not use OroGet to reach the router, other devices at home or programs on this PC.
// Such an address only works when the link itself is on that same host, so a NAS or a local server still does.

// guard sends the requests of one download. Every redirect passes through it again.
type guard struct {
	home string // host of the link itself
	auto bool   // taken over from the browser without a press: a public name may not lead home at all
}

var nat64 = netip.MustParsePrefix("64:ff9b::/96")
var ownNets = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10")} // this host, carrier and Tailscale addresses

// inside tells whether an address belongs to this PC or a local network.
// 198.18.0.0/15 is left out on purpose: proxy programs give such addresses to ordinary sites.
func inside(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if nat64.Contains(ip) {
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte(b[12:]))
	}
	for _, n := range ownNets {
		if n.Contains(ip) {
			return true
		}
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255})
}

// localName tells from the name alone that a host is on this PC or a local network.
func localName(h string) bool {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if ip, err := netip.ParseAddr(h); err == nil {
		return inside(ip)
	}
	last := h[strings.LastIndex(h, ".")+1:]
	if last == h || strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x") { // one word, or a number written in an unusual way
		return true
	}
	switch last {
	case "localhost", "local", "lan", "internal", "intranet", "home", "corp":
		return true
	}
	return strings.HasSuffix(h, ".home.arpa")
}

func errInside() error {
	return fatal("網站想叫 OroGet 連去你部機或者屋企網絡，已經擋住")
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	h := r.URL.Hostname()
	if localName(g.home) || (strings.EqualFold(h, g.home) && !g.auto) {
		return transport.RoundTrip(r)
	}
	err := error(nil)
	if localName(h) {
		err = errInside()
	} else if p, e := pickProxy(r); e != nil {
		err = e
	} else if p != nil { // the proxy looks up the name, so only the name can be checked here
		return transport.RoundTrip(r)
	}
	if err != nil {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, err
	}
	return outside.RoundTrip(r)
}

// outside connects directly, and only to public addresses. The check is on the address really used, after the name was looked up.
var outside = func() *http.Transport {
	t := newTransport()
	t.Proxy = nil
	t.DialContext = (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second, ControlContext: func(_ context.Context, _, addr string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(addr)
		if err != nil || inside(a.Addr()) {
			return errInside()
		}
		return nil
	}}).DialContext
	return t
}()

func (t *Task) guard() guard {
	u, err := url.Parse(t.URL)
	if err != nil {
		return guard{auto: true, home: "invalid.invalid"}
	}
	return guard{u.Hostname(), t.Auto}
}
