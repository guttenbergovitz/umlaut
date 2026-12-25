// Package webauth holds the HTTP sign-in pieces shared by the API and the admin panel: the
// client address a sign-in is counted against, the session cookie and CSRF header names,
// and the sign-in failure limit. It has no domain logic.
package webauth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// Names and limits shared by every sign-in surface.
const (
	SessionCookie = "umlaut_session"
	CSRFHeader    = "X-CSRF-Token"
	MaxFailures   = 10
	FailureWindow = 15 * time.Minute
)

// NewSignInLimiter returns the limiter for failed sign-ins: MaxFailures per FailureWindow, per
// address and per login.
func NewSignInLimiter() identity.RateLimitStore {
	return identity.NewLimiter(MaxFailures, FailureWindow, time.Now).Store()
}

// SignInKeys returns the limiter keys a sign-in is counted against: the client address and the
// normalised login.
func SignInKeys(r *http.Request, trusted []netip.Addr, login string) (ipKey, userKey string) {
	return "ip:" + ClientIP(r, trusted), "user:" + strings.ToLower(strings.TrimSpace(login))
}

// SetSessionCookie stores the session token. It is HttpOnly and SameSite=Strict, and Secure
// when the request arrived over TLS.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil,
		MaxAge:   int(identity.SessionTTL / time.Second),
	})
}

// ClearSessionCookie removes the session cookie.
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// ClientIP returns the address a sign-in is counted against. The forwarded address is
// used only when the connection comes from a trusted proxy, so a client cannot choose
// its own address by sending a header (as in the reference).
func ClientIP(r *http.Request, trusted []netip.Addr) string {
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
