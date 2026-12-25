package webauth_test

import (
	"context"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

func TestClientIP_ForwardedAddressOnlyFromTrustedProxy(t *testing.T) {
	trusted := []netip.Addr{netip.MustParseAddr("10.0.0.1")}

	fromProxy := httptest.NewRequestWithContext(context.Background(), "POST", "/admin/login", nil)
	fromProxy.RemoteAddr = "10.0.0.1:5000"
	fromProxy.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	if got := webauth.ClientIP(fromProxy, trusted); got != "203.0.113.7" {
		t.Fatalf("trusted proxy: ip = %q, want 203.0.113.7", got)
	}

	// The client wrote the left entry itself; the proxy appended the address it saw.
	fromProxy.Header.Set("X-Forwarded-For", "192.0.2.1, 203.0.113.7")
	if got := webauth.ClientIP(fromProxy, trusted); got != "203.0.113.7" {
		t.Fatalf("spoofed entry: ip = %q, want 203.0.113.7", got)
	}

	direct := httptest.NewRequestWithContext(context.Background(), "POST", "/admin/login", nil)
	direct.RemoteAddr = "198.51.100.9:6000"
	direct.Header.Set("X-Forwarded-For", "203.0.113.7")
	if got := webauth.ClientIP(direct, trusted); got != "198.51.100.9" {
		t.Fatalf("untrusted peer: ip = %q, want its own address", got)
	}
}

func TestSignInKeys_CountByAddressAndLogin(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), "POST", "/admin/login", nil)
	r.RemoteAddr = "198.51.100.9:6000"
	ip, user := webauth.SignInKeys(r, nil, "  Root ")
	if ip != "ip:198.51.100.9" || user != "user:root" {
		t.Fatalf("keys = %q, %q", ip, user)
	}
}
