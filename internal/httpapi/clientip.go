package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientIP returns the address a sign-in is counted against. The forwarded address is
// used only when the connection comes from a trusted proxy, so a client cannot choose
// its own address by sending a header (as in the reference).
func clientIP(r *http.Request, trusted []netip.Addr) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	if p, err := netip.ParseAddr(peer); err == nil && containsAddr(trusted, p) {
		if fwd := forwardedAddress(r); fwd != "" {
			return fwd
		}
	}
	return peer
}

func forwardedAddress(r *http.Request) string {
	raw := r.Header.Get("X-Forwarded-For")
	if first, _, ok := strings.Cut(raw, ","); ok {
		raw = first
	}
	if raw == "" {
		raw = r.Header.Get("X-Real-IP")
	}
	if a, err := netip.ParseAddr(strings.TrimSpace(raw)); err == nil {
		return a.String()
	}
	return ""
}

func containsAddr(list []netip.Addr, a netip.Addr) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}
