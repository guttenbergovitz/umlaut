package schema_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestPreviewURL(t *testing.T) {
	for template, ok := range map[string]bool{
		"https://site.example/preview?t={token}&id={id}": true,
		"http://localhost:4321/{type}/{locale}#{token}":  true,
		"https://site.example/preview?id={id}":           false, // no token
		"/preview?t={token}":                             false, // not absolute
		"javascript:alert('{token}')":                    false,
		"https://site.example/{slug}?t={token}":          false, // unknown placeholder
		"https://{token}.example/":                       false, // the host must not vary
	} {
		if err := schema.CheckPreviewURL(template); (err == nil) != ok {
			t.Errorf("CheckPreviewURL(%q) = %v, want ok=%v", template, err, ok)
		}
	}
	if _, err := schema.Load([]byte("collections:\n  a:\n    preview_url: nonsense\n    fields:\n      t: {type: text}\n")); err == nil {
		t.Error("a model with a bad preview_url loaded")
	}
}
