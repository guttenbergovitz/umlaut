package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func deprecationFixture(d map[string]Deprecation) *http.ServeMux {
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	mux := http.NewServeMux()
	registerRoutes(mux, []route{{"GET /old", ok}, {"GET /new", ok}}, d)
	return mux
}

func TestDeprecatedRouteAnswersDeprecationAndSunset(t *testing.T) {
	since := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	sunset := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
	mux := deprecationFixture(map[string]Deprecation{"GET /old": {Since: since, Sunset: sunset}})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/old", nil))

	if got, want := rec.Header().Get("Deprecation"), "@"+strconv.FormatInt(since.Unix(), 10); got != want {
		t.Errorf("Deprecation = %q, want %q (RFC 9745 structured date)", got, want)
	}
	if got, want := rec.Header().Get("Sunset"), sunset.Format(http.TimeFormat); got != want {
		t.Errorf("Sunset = %q, want %q (RFC 8594 HTTP date)", got, want)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("deprecated route status = %d, want the handler's own status", rec.Code)
	}
}

func TestDeprecatedRouteWithoutSunsetOmitsSunset(t *testing.T) {
	mux := deprecationFixture(map[string]Deprecation{"GET /old": {Since: time.Unix(1780272000, 0)}})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/old", nil))

	if rec.Header().Get("Deprecation") == "" {
		t.Error("Deprecation header missing on a deprecated route")
	}
	if got := rec.Header().Get("Sunset"); got != "" {
		t.Errorf("Sunset = %q, want none when the removal date is unknown", got)
	}
}

func TestUndeprecatedRouteHasNoDeprecationHeaders(t *testing.T) {
	mux := deprecationFixture(map[string]Deprecation{"GET /old": {Since: time.Unix(1780272000, 0)}})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/new", nil))

	if got := rec.Header().Get("Deprecation"); got != "" {
		t.Errorf("Deprecation = %q on a route that is not deprecated", got)
	}
	if got := rec.Header().Get("Sunset"); got != "" {
		t.Errorf("Sunset = %q on a route that is not deprecated", got)
	}
}
