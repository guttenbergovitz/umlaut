package httpapi

import (
	"net/http"
	"strconv"
	"time"
)

// Deprecation marks a route as deprecated (ADR 0022). Since is when the route was deprecated and
// Sunset is when it will be removed; a zero Sunset means the removal date is not known yet.
type Deprecation struct {
	Since  time.Time
	Sunset time.Time
}

// deprecations lists the deprecated routes by ServeMux pattern. A route listed here answers
// Deprecation and Sunset headers, and its contract operation is marked deprecated (ADR 0022).
var deprecations = map[string]Deprecation{
	// Full-replacement PUT is deprecated by ADR 0076; removed in /api/v2 after the ADR 0022 window.
	"PUT /api/v1/{type}/{id}": {Since: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)},
}

// registerRoutes installs every route on the mux. A route listed in deprecations is wrapped so
// that its responses carry the deprecation headers.
func registerRoutes(mux *http.ServeMux, routes []route, deprecations map[string]Deprecation) {
	for _, r := range routes {
		handler := r.Handler
		if d, ok := deprecations[r.Pattern]; ok {
			handler = withDeprecation(d, handler)
		}
		mux.HandleFunc(r.Pattern, handler)
	}
}

// withDeprecation sets Deprecation (RFC 9745, a structured date) and, when known, Sunset
// (RFC 8594, an HTTP date) before the handler runs.
func withDeprecation(d Deprecation, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Deprecation", "@"+strconv.FormatInt(d.Since.Unix(), 10))
		if !d.Sunset.IsZero() {
			w.Header().Set("Sunset", d.Sunset.UTC().Format(http.TimeFormat))
		}
		next(w, r)
	}
}
