package httpapi

import (
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// checkSignInLimit refuses a sign-in that the failure limit blocks. It answers 429 and
// records the refusal; otherwise it returns the keys to count a failure against.
func (h *handler) checkSignInLimit(w http.ResponseWriter, r *http.Request, login string) (ipKey, userKey string, ok bool) {
	ipKey, userKey = webauth.SignInKeys(r, h.trusted, login)
	retry, blocked, err := h.limiter.Blocked(r.Context(), ipKey, userKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, limiterDown)
		return ipKey, userKey, false
	}
	if blocked {
		_ = h.ids.Record(r.Context(), identity.AuditEvent{Actor: "anonymous", Action: "login.rate_limited", Target: login})
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(retry.Seconds())))))
		writeError(w, http.StatusTooManyRequests, "too many failed sign-in attempts; wait and try again")
		return ipKey, userKey, false
	}
	return ipKey, userKey, true
}

// limiterDown is the answer when the failure limit cannot be read or written. Sign-in then stops,
// because going on would allow unlimited guesses.
const limiterDown = "could not check the sign-in limit; try again later"

// signInFailed counts one failure. When it cannot, it answers the request and returns false.
func (h *handler) signInFailed(w http.ResponseWriter, r *http.Request, ipKey, userKey, login string) bool {
	_ = h.ids.Record(r.Context(), identity.AuditEvent{Actor: "anonymous", Action: "login.failed", Target: login})
	if err := h.limiter.RecordFailure(r.Context(), ipKey, userKey); err != nil {
		writeError(w, http.StatusInternalServerError, limiterDown)
		return false
	}
	return true
}

// clearFailures forgets a login's failures. An error only leaves the count in place, so the
// sign-in that succeeded goes on.
func (h *handler) clearFailures(r *http.Request, userKey string) {
	_ = h.limiter.Clear(r.Context(), userKey)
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
		Code     string `json:"code"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	ipKey, userKey, ok := h.checkSignInLimit(w, r, body.Login)
	if !ok {
		return
	}
	started, err := h.ids.StartSession(r.Context(), body.Login, body.Password, body.Code)
	if err != nil {
		if errors.Is(err, identity.ErrSecondFactorRequired) {
			writeError(w, http.StatusUnauthorized, identity.ErrSecondFactorRequired.Error())
			return
		}
		if errors.Is(err, identity.ErrInvalidCredentials) || errors.Is(err, identity.ErrInvalidCode) {
			if !h.signInFailed(w, r, ipKey, userKey, body.Login) {
				return
			}
			writeError(w, http.StatusUnauthorized, "invalid login, password or code")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not start a session")
		return
	}
	h.clearFailures(r, userKey)
	webauth.SetSessionCookie(w, r, started.Token, h.trusted...)
	writeJSON(w, http.StatusCreated, map[string]any{"login": started.User.Login, "role": started.User.Role, "csrf_token": started.CSRF})
}

// currentSession says who the session cookie belongs to, with its CSRF token.
func (h *handler) currentSession(w http.ResponseWriter, r *http.Request) {
	if h.ids == nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	c, err := r.Cookie(webauth.SessionCookie)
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
	c, err := r.Cookie(webauth.SessionCookie)
	if h.ids == nil || err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	if err := h.ids.EndSession(r.Context(), c.Value); err != nil {
		writeError(w, http.StatusInternalServerError, "could not end the session")
		return
	}
	webauth.ClearSessionCookie(w)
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
		c, err := r.Cookie(webauth.SessionCookie)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if err := h.ids.VerifyCSRF(r.Context(), c.Value, r.Header.Get(webauth.CSRFHeader)); err != nil {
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
