package media_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
)

func TestDefaultPresets_AreTheReferencesThree(t *testing.T) {
	want := map[string]derive.Preset{
		"thumb": {Name: "thumb", Width: 320, Height: 320, Fit: "cover"},
		"card":  {Name: "card", Width: 800, Height: 600, Fit: "cover"},
		"large": {Name: "large", Width: 1600, Height: 0, Fit: "scale-down"},
	}
	got := media.DefaultPresets()
	if len(got) != len(want) {
		t.Fatalf("defaults = %d presets, want %d", len(got), len(want))
	}
	for _, p := range got {
		if w, ok := want[p.Name]; !ok || p != w {
			t.Errorf("default %+v, want %+v", p, w)
		}
	}
}

func TestLoadPresets_ReadsTheFile(t *testing.T) {
	got, err := media.LoadPresets([]byte("presets:\n  hero:\n    width: 1200\n    height: 630\n    fit: cover\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (derive.Preset{Name: "hero", Width: 1200, Height: 630, Fit: "cover"}) {
		t.Fatalf("presets = %+v, want one hero preset", got)
	}
}

// A preset file is validated when the server starts, so a mistake is found before any request.
func TestLoadPresets_RefusesBadFiles(t *testing.T) {
	bad := map[string]string{
		"unknown key":    "presets:\n  hero: {width: 10, height: 10, fit: cover, colour: red}\n",
		"unknown fit":    "presets:\n  hero: {width: 10, height: 10, fit: stretch}\n",
		"uppercase name": "presets:\n  Hero: {width: 10, height: 10, fit: cover}\n",
		"no size":        "presets:\n  hero: {width: 0, height: 0, fit: cover}\n",
		"negative width": "presets:\n  hero: {width: -5, height: 10, fit: cover}\n",
		"not yaml":       "presets: [",
	}
	for name, text := range bad {
		if _, err := media.LoadPresets([]byte(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
