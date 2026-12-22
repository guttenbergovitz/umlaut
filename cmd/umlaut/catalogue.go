package main

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// catalogueThemes are the themes the catalogue page can fix on its root. An empty theme leaves
// the choice to the page's theme toggle.
var catalogueThemes = map[string]bool{"": true, "royal": true, "dark": true, "light": true}

// catalogueHandler serves the component catalogue at GET /dev/catalogue?theme=. It is mounted only
// when UMLAUT_CATALOGUE=1, and it reads no content and needs no sign-in.
func catalogueHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		theme := r.URL.Query().Get("theme")
		if !catalogueThemes[theme] {
			http.Error(w, "unknown theme", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := ui.Catalogue(ui.CatalogueProps{Theme: theme}).Render(r.Context(), w); err != nil {
			http.Error(w, "could not render the catalogue", http.StatusInternalServerError)
		}
	})
}
