package httpapi

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// sessionCookie holds the session token. The panel reads its CSRF token from the response
// of sign-in and from GET /api/v1/admin/session.
const (
	sessionCookie = "umlaut_session"
	csrfHeader    = "X-CSRF-Token"
)

// checkSignInLimit refuses a sign-in that the failure limit blocks. It answers 429 and
// records the refusal; otherwise it returns the keys to count a failure against.
func (h *handler) checkSignInLimit(w http.ResponseWriter, r *http.Request, login string) (ipKey, userKey string, ok bool) {
	ipKey = "ip:" + clientIP(r, h.trusted)
	userKey = "user:" + strings.ToLower(strings.TrimSpace(login))
	if retry, blocked := h.limiter.Blocked(ipKey, userKey); blocked {
		_ = h.ids.Record(r.Context(), identity.AuditEvent{Actor: "anonymous", Action: "login.rate_limited", Target: login})
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(retry.Seconds())))))
		writeError(w, http.StatusTooManyRequests, "too many failed sign-in attempts; wait and try again")
		return ipKey, userKey, false
	}
	return ipKey, userKey, true
}

func (h *handler) signInFailed(r *http.Request, ipKey, userKey, login string) {
	_ = h.ids.Record(r.Context(), identity.AuditEvent{Actor: "anonymous", Action: "login.failed", Target: login})
	h.limiter.RecordFailure(ipKey, userKey)
}

// startSession signs in with a login and password and sets the session cookie. The CSRF
// token is in the body; the panel sends it back in a header on every write.
func (h *handler) startSession(w http.ResponseWriter, r *http.Request) {
	if h.ids == nil {
		writeError(w, http.StatusUnauthorized, "invalid login or password")
		return
	}
	var body struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	ipKey, userKey, ok := h.checkSignInLimit(w, r, body.Login)
	if !ok {
		return
	}
	started, err := h.ids.StartSession(r.Context(), body.Login, body.Password)
	if err != nil {
		if errors.Is(err, identity.ErrInvalidCredentials) {
			h.signInFailed(r, ipKey, userKey, body.Login)
			writeError(w, http.StatusUnauthorized, "invalid login or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not start a session")
		return
	}
	h.limiter.Clear(userKey)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    started.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil,
		MaxAge:   int(identity.SessionTTL / time.Second),
	})
	writeJSON(w, http.StatusCreated, map[string]any{"login": started.User.Login, "role": started.User.Role, "csrf_token": started.CSRF})
}

// currentSession says who the session cookie belongs to, with its CSRF token.
func (h *handler) currentSession(w http.ResponseWriter, r *http.Request) {
	if h.ids == nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	u, err := h.ids.SessionUser(r.Context(), c.Value)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	csrf, err := h.ids.SessionCSRF(r.Context(), c.Value)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"login": u.Login, "role": u.Role, "csrf_token": csrf})
}

// endSession ends the session and clears the cookie. The guard has already checked the
// CSRF token.
func (h *handler) endSession(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookie)
	if h.ids == nil || err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	if err := h.ids.EndSession(r.Context(), c.Value); err != nil {
		writeError(w, http.StatusInternalServerError, "could not end the session")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

// guard checks the CSRF token of a write made with a session cookie (ADR 0017 of the
// reference). Reads, bearer-token calls and sign-in need none: a bearer token is not sent
// by the browser on its own, and sign-in starts the session.
func (h *handler) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.ids == nil || r.Method == http.MethodGet || r.Method == http.MethodHead ||
			r.Method == http.MethodOptions || r.Header.Get("Authorization") != "" ||
			(r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/session") {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if err := h.ids.VerifyCSRF(r.Context(), c.Value, r.Header.Get(csrfHeader)); err != nil {
			if errors.Is(err, identity.ErrUnauthenticated) {
				writeError(w, http.StatusUnauthorized, "unauthorised")
				return
			}
			writeError(w, http.StatusForbidden, "missing or wrong CSRF token")
			return
		}
		next.ServeHTTP(w, r)
	})
}
