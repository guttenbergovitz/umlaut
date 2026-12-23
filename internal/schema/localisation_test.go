package schema

import (
	"slices"
	"strings"
	"testing"
)

func TestSchema_LocalisationConfigAndFallbacks(t *testing.T) {
	model, err := Load([]byte(`
locales:
  default: en
  supported: [en, pl, pt, pt-BR]
  fallbacks:
    pt-BR: [pt, en]
collections:
  pages:
    localisation:
      mode: document
      fallback: chain
      public_fallback: none
    fields:
      title: {type: text, required: true}
  articles:
    localisation:
      mode: fields
    fields:
      title: {type: text, localized: true}
      slug: {type: slug}
`))
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	pages := model.Collections["pages"]
	if got := model.Locales.FallbackChain(pages.Localisation, "pt-BR", false); !slices.Equal(got, []string{"pt-BR", "pt", "en"}) {
		t.Fatalf("editorial chain = %v, want [pt-BR pt en]", got)
	}
	if got := model.Locales.FallbackChain(pages.Localisation, "pt-BR", true); !slices.Equal(got, []string{"pt-BR"}) {
		t.Fatalf("public chain = %v, want [pt-BR]", got)
	}
	if got := model.Locales.FallbackChain(LocalisationPolicy{Fallback: FallbackDefault}, "pl", false); !slices.Equal(got, []string{"pl", "en"}) {
		t.Fatalf("default fallback chain = %v, want [pl en]", got)
	}
}

func TestSchema_LocalisationRejectsInvalidConfig(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"default not supported": {
			"locales:\n  default: en\n  supported: [pl]\ncollections:\n  a:\n    fields:\n      t: {type: text}\n",
			"not in supported",
		},
		"fallback cycle": {
			"locales:\n  default: en\n  supported: [en, a, b]\n  fallbacks:\n    a: [b]\n    b: [a]\ncollections:\n  x:\n    fields:\n      t: {type: text}\n",
			"cycle",
		},
		"localized in shared mode": {
			"locales:\n  default: en\n  supported: [en, pl]\ncollections:\n  x:\n    fields:\n      t: {type: text, localized: true}\n",
			"requires localisation.mode",
		},
		"unknown mode": {
			"locales:\n  default: en\n  supported: [en]\ncollections:\n  x:\n    localisation: {mode: magic}\n    fields:\n      t: {type: text}\n",
			"unknown localisation mode",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load([]byte(tc.src))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
