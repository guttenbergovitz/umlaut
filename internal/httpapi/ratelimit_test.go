package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// postFrom sends a sign-in request from a given peer, with an optional forwarded header.
func postFrom(t *testing.T, h http.Handler, peer, forwarded, login, pw string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), "POST", "/api/v1/auth/token",
		strings.NewReader(`{"login":"`+login+`","password":"`+pw+`"}`))
	req.RemoteAddr = peer
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuthToken_LocksTheLoginAfterTenFailures(t *testing.T) {
	h, _, _ := newAccessServer(t)
	for i := 0; i < 10; i++ {
		if rec := postFrom(t, h, "192.0.2.10:1000", "", "root", "wrong wrong wrong"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, rec.Code)
		}
	}
	rec := postFrom(t, h, "192.0.2.10:1000", "", "root", accessPassword)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("locked sign-in = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}
}

func TestAuthToken_ForwardedAddressIsTrustedOnlyFromAProxy(t *testing.T) {
	h, _, _ := newAccessServerWith(t, TrustedProxies(netip.MustParseAddr("10.0.0.1")))
	// Behind the trusted proxy, two clients are counted separately.
	for i := 0; i < 10; i++ {
		postFrom(t, h, "10.0.0.1:4000", "203.0.113.1", "u"+string(rune('a'+i)), "wrong wrong wrong")
	}
	if rec := postFrom(t, h, "10.0.0.1:4000", "203.0.113.1", "other", "wrong wrong wrong"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("same forwarded client after 10 failures = %d, want 429", rec.Code)
	}
	if rec := postFrom(t, h, "10.0.0.1:4000", "203.0.113.2", "root", accessPassword); rec.Code != http.StatusCreated {
		t.Fatalf("a different forwarded client = %d, want 201", rec.Code)
	}
}

func TestAuthToken_ForgedForwardedHeaderFromAnUntrustedPeerIsIgnored(t *testing.T) {
	h, _, _ := newAccessServerWith(t, TrustedProxies(netip.MustParseAddr("10.0.0.1")))
	for i := 0; i < 10; i++ {
		postFrom(t, h, "198.51.100.9:4000", "203.0.113."+string(rune('1'+i)), "u"+string(rune('a'+i)), "wrong wrong wrong")
	}
	// Each attempt claimed a new address, but the real peer is one: it must be blocked.
	if rec := postFrom(t, h, "198.51.100.9:4000", "203.0.113.99", "root", accessPassword); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("forged addresses escaped the limit: %d, want 429", rec.Code)
	}
}
