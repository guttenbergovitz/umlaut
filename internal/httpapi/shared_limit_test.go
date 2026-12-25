package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// downLimits stands for a shared limit store that cannot be reached.
type downLimits struct{}

func (downLimits) Blocked(context.Context, ...string) (time.Duration, bool, error) {
	return 0, false, errors.New("down")
}
func (downLimits) RecordFailure(context.Context, ...string) error { return errors.New("down") }
func (downLimits) Clear(context.Context, string) error            { return errors.New("down") }

func TestSharedLimit_UnreachableStoreStopsSignInAndBearer(t *testing.T) {
	h, _, _ := newAccessServerWith(t, RateLimits(downLimits{}))
	if rec := signIn(t, h, "root", accessPassword); rec.Code != http.StatusInternalServerError {
		t.Fatalf("sign-in with the limit store down = %d, want 500", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles", "", "guess"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("bearer request with the limit store down = %d, want 500", rec.Code)
	}
}
