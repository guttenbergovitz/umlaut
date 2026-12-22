package media

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/guttenbergovitz/umlaut/internal/media/derive"
)

// DefaultPresets are the three presets used when MEDIA_PRESETS is not set (ADR 0027): a square
// thumbnail, a card and a large image that is never enlarged.
func DefaultPresets() []derive.Preset {
	return []derive.Preset{
		{Name: "card", Width: 800, Height: 600, Fit: "cover"},
		{Name: "large", Width: 1600, Height: 0, Fit: "scale-down"},
		{Name: "thumb", Width: 320, Height: 320, Fit: "cover"},
	}
}

var (
	presetName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	presetFits = map[string]bool{"cover": true, "contain": true, "fill": true, "scale-down": true}
)

// LoadPresets reads a preset file: a presets map of name to width, height and fit. Unknown keys and
// invalid presets are refused, so a mistake stops the server at startup, not at the first request.
func LoadPresets(data []byte) ([]derive.Preset, error) {
	var file struct {
		Presets map[string]struct {
			Width  int    `yaml:"width"`
			Height int    `yaml:"height"`
			Fit    string `yaml:"fit"`
		} `yaml:"presets"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("presets: %w", err)
	}
	if len(file.Presets) == 0 {
		return nil, errors.New("presets: at least one preset is required")
	}
	out := make([]derive.Preset, 0, len(file.Presets))
	for name, p := range file.Presets {
		switch {
		case !presetName.MatchString(name):
			return nil, fmt.Errorf("presets: name %q must be lowercase letters, digits and hyphens", name)
		case !presetFits[p.Fit]:
			return nil, fmt.Errorf("presets: %q has fit %q; want cover, contain, fill or scale-down", name, p.Fit)
		case p.Width < 0 || p.Height < 0 || (p.Width == 0 && p.Height == 0):
			return nil, fmt.Errorf("presets: %q needs a positive width or height, not negative", name)
		}
		out = append(out, derive.Preset{Name: name, Width: p.Width, Height: p.Height, Fit: p.Fit})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
