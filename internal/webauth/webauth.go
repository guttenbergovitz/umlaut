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
// when the request arrived over TLS directly or from a peer in trusted that forwards an
// https X-Forwarded-Proto entry. Untrusted X-Forwarded-Proto headers are ignored.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, trusted ...netip.Addr) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil || forwardedHTTPS(r, trusted),
		MaxAge:   int(identity.SessionTTL / time.Second),
	})
}

func forwardedHTTPS(r *http.Request, trusted []netip.Addr) bool {
	if len(trusted) == 0 {
		return false
	}
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	p, err := netip.ParseAddr(peer)
	if err != nil || !containsAddr(trusted, p) {
		return false
	}
	raw := strings.Join(r.Header.Values("X-Forwarded-Proto"), ",")
	if i := strings.LastIndexByte(raw, ','); i >= 0 {
		raw = raw[i+1:]
	}
	return strings.EqualFold(strings.TrimSpace(raw), "https")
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
		if fwd := forwardedAddress(r, trusted); fwd != "" {
			return fwd
		}
	}
	return peer
}

// forwardedAddress returns the address the nearest untrusted hop had. A proxy appends to
// X-Forwarded-For, so only the right end is written by a proxy we trust; anything left of it may
// have been sent by the client.
func forwardedAddress(r *http.Request, trusted []netip.Addr) string {
	raw := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if raw == "" {
		raw = r.Header.Get("X-Real-IP")
	}
	hops := strings.Split(raw, ",")
	var last string
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		last = a.String()
		if !containsAddr(trusted, a) {
			break
		}
	}
	return last
}

func containsAddr(list []netip.Addr, a netip.Addr) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}
