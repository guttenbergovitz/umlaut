package ui

import (
	"strings"
	"testing"
)

func TestCatalogue_ShowsEveryComponentInItsStates(t *testing.T) {
	got := render(t, Catalogue(CatalogueProps{Theme: "dark"}))
	assertContains(t, got,
		`data-theme="dark"`,
		">Primary<", ">Secondary<", ">Danger<", "disabled",
		">Neutral<", ">Accent<", ">Success<", ">Danger<",
		"Alert message",
		"Field with error", "Field read only", "Field with help",
		"Choose one", "Checkbox checked",
		"Panel title", "Table header",
		`data-theme-choice="royal"`, `data-theme-choice="dark"`, `data-theme-choice="light"`,
		"Create and select",
	)
	for _, name := range IconNames() {
		if !strings.Contains(got, name) {
			t.Errorf("catalogue lacks icon %q", name)
		}
	}
	if len(IconNames()) == 0 {
		t.Fatal("no icons to show")
	}
}

func TestCatalogue_WithoutThemeLeavesTheRootToTheToggle(t *testing.T) {
	got := render(t, Catalogue(CatalogueProps{}))
	if strings.Contains(got, `data-theme="`) {
		t.Error("an unset theme must not fix the root theme")
	}
}

// The theme script must leave a theme the server set alone, or a fixed page would show the stored
// choice instead.
func TestThemeScript_KeepsAFixedTheme(t *testing.T) {
	if !strings.Contains(themeScript, "if(r.dataset.theme)return") {
		t.Error("the theme script overwrites a theme the server already set")
	}
}
