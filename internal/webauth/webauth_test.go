package webauth_test

import (
	"context"
	"crypto/tls"
	"net/http"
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

func TestSetSessionCookie_SecureHonoursOnlyTrustedProxyProto(t *testing.T) {
	proxy := netip.MustParseAddr("10.0.0.1")
	cases := []struct {
		name    string
		remote  string
		proto   string
		tls     bool
		trusted []netip.Addr
		wantSec bool
	}{
		{name: "direct TLS", remote: "127.0.0.1:1234", tls: true, wantSec: true},
		{name: "trusted proxy https", remote: "10.0.0.1:1234", proto: "https", trusted: []netip.Addr{proxy}, wantSec: true},
		{name: "trusted proxy case and chain", remote: "10.0.0.1:1234", proto: "http, HTTPS", trusted: []netip.Addr{proxy}, wantSec: true},
		{name: "trusted proxy client-spoofed left entry", remote: "10.0.0.1:1234", proto: "https, http", trusted: []netip.Addr{proxy}, wantSec: false},
		{name: "trusted proxy plain http", remote: "10.0.0.1:1234", proto: "http", trusted: []netip.Addr{proxy}, wantSec: false},
		{name: "untrusted peer spoofs proto", remote: "203.0.113.9:1234", proto: "https", trusted: []netip.Addr{proxy}, wantSec: false},
		{name: "no trusted proxies configured", remote: "10.0.0.1:1234", proto: "https", trusted: nil, wantSec: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com/admin", nil)
			r.RemoteAddr = tc.remote
			if tc.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tc.proto)
			}
			if tc.tls {
				r.TLS = &tls.ConnectionState{}
			}
			rec := httptest.NewRecorder()
			webauth.SetSessionCookie(rec, r, "tok", tc.trusted...)
			var found *http.Cookie
			for _, c := range rec.Result().Cookies() {
				if c.Name == webauth.SessionCookie {
					found = c
				}
			}
			if found == nil {
				t.Fatal("session cookie not set")
			}
			if found.Secure != tc.wantSec {
				t.Errorf("Secure = %v, want %v", found.Secure, tc.wantSec)
			}
			if !found.HttpOnly || found.SameSite != http.SameSiteStrictMode {
				t.Errorf("cookie flags weakened: %+v", found)
			}
		})
	}
}
