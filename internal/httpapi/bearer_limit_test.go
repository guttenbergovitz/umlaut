package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/webauth"
)

// doFrom is do from a given client address, with the bearer token as given.
func doFrom(t *testing.T, h http.Handler, remote, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/articles?pattern=all", strings.NewReader(""))
	req.RemoteAddr = remote
	req.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// tokenServer serves the example model with a static administrator token.
func tokenServer(t *testing.T, token string) http.Handler {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(content.NewService(model, content.NewMemoryRepository()), token)
}

// Bearer guesses from one client address are limited like failed sign-ins (ADR 0012, umlaut-ffr).
// Once blocked, that address gets 429 even with the right token; another address is not affected.
func TestBearerLimit_GuessesFromOneAddressAreBlocked(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	h := tokenServer(t, token)

	const attacker = "198.51.100.7:4000"
	blockedAt := 0
	for i := 1; i <= webauth.MaxFailures+5; i++ {
		rec := doFrom(t, h, attacker, "wrong-guess-"+strconv.Itoa(i))
		if rec.Code == http.StatusTooManyRequests {
			blockedAt = i
			if rec.Header().Get("Retry-After") == "" {
				t.Fatal("429 has no Retry-After")
			}
			break
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("wrong token = %d, want 401", rec.Code)
		}
	}
	if blockedAt == 0 {
		t.Fatal("no block after repeated wrong tokens")
	}
	if got := doFrom(t, h, attacker, token); got.Code != http.StatusTooManyRequests {
		t.Fatalf("right token from a blocked address = %d, want 429", got.Code)
	}
	if got := doFrom(t, h, "203.0.113.9:4000", token); got.Code != http.StatusOK {
		t.Fatalf("right token from another address = %d, want 200", got.Code)
	}
}
