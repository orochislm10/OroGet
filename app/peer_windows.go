package main

import (
	"encoding/binary"
	"net"
	"net/netip"
	"syscall"
	"unsafe"
)

// Every account on the PC can connect to 127.0.0.1. So OroGet looks up which program is at the other end,
// and only talks to programs of the same Windows user.

// sameUser tells whether the socket at address own, connected to address other, belongs to a program of this user.
func sameUser(own, other net.Addr) bool {
	a, e1 := netip.ParseAddrPort(own.String())
	b, e2 := netip.ParseAddrPort(other.String())
	if e1 != nil || e2 != nil {
		return false
	}
	pid := socketOwner(a, b)
	return pid != 0 && userOf(pid) != "" && userOf(pid) == userOf(uint32(syscall.Getpid()))
}

func socketOwner(own, other netip.AddrPort) uint32 {
	var n uint32 = 1 << 15
	for i := 0; i < 5; i++ {
		b := make([]byte, n)
		r := call(iphlpapi, "GetExtendedTcpTable", uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, 2, 5, 0) // IPv4, all with owner
		if r == 122 {                                                                                                       // the table is larger; n now holds the size
			n += 4096
			continue
		}
		if r != 0 {
			return 0
		}
		addr := func(p []byte) netip.AddrPort {
			return netip.AddrPortFrom(netip.AddrFrom4([4]byte(p[:4])), binary.BigEndian.Uint16(p[4:]))
		}
		for k := 0; k < int(binary.LittleEndian.Uint32(b)) && 4+(k+1)*24 <= len(b); k++ {
			w := b[4+k*24:]
			if addr(w[4:]) == own && addr(w[12:]) == other {
				return binary.LittleEndian.Uint32(w[20:])
			}
		}
		return 0
	}
	return 0
}

// userOf gives the account a program runs under, "" when Windows does not tell.
func userOf(pid uint32) string {
	h, err := syscall.OpenProcess(0x1000, false, pid) // only basic information
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	var t syscall.Token
	if syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &t) != nil {
		return ""
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return ""
	}
	s, _ := u.User.Sid.String()
	return s
}
