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
