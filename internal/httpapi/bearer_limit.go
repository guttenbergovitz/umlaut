package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// guardBearer limits guessed bearer tokens per client address, with the same limit as failed
// sign-ins (ADR 0012, umlaut-ffr). While an address is blocked, its bearer requests get 429 before
// the token is checked, so a guessing run cannot keep trying. A request with no bearer header is
// not counted.
func (h *handler) guardBearer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			next(w, r)
			return
		}
		ipKey, _ := webauth.SignInKeys(r, h.trusted, "")
		key := "bearer|" + ipKey
		retry, blocked, err := h.limiter.Blocked(r.Context(), key)
		if err != nil {
			writeError(w, http.StatusInternalServerError, limiterDown)
			return
		}
		if blocked {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Max(1, math.Ceil(retry.Seconds())))))
			writeError(w, http.StatusTooManyRequests, "too many failed token attempts; wait and try again")
			return
		}
		if _, valid := h.resolve(r); !valid {
			if err := h.limiter.RecordFailure(r.Context(), key); err != nil {
				writeError(w, http.StatusInternalServerError, limiterDown)
				return
			}
		}
		next(w, r)
	}
}
