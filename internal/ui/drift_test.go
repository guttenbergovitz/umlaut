package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// vendoredAssets are the admin files copied from the reference checkout by task ui:assets. The
// licence is copied as it is; the others have the product name replaced.
var vendoredAssets = []string{"admin.css", "components.css", "admin.js", "components.js", "favicon.svg", "LUCIDE-LICENSE.txt"}

// TestAssets_MatchTheReferenceAfterRename checks that the vendored admin files still match the
// reference checkout, after the same product-name replacement ui:assets makes. It runs only when
// UMLAUT_UI_REFERENCE and UMLAUT_UI_FROM are set, so it does not need the checkout to pass.
func TestAssets_MatchTheReferenceAfterRename(t *testing.T) {
	ref, from := os.Getenv("UMLAUT_UI_REFERENCE"), os.Getenv("UMLAUT_UI_FROM")
	if ref == "" || from == "" {
		t.Skip("set UMLAUT_UI_REFERENCE and UMLAUT_UI_FROM to check the vendored assets against the reference")
	}
	rename := regexp.MustCompile("(?i)" + regexp.QuoteMeta(from))
	for _, name := range vendoredAssets {
		want, err := os.ReadFile(filepath.Join(ref, name))
		if err != nil {
			t.Fatalf("reference %s: %v", name, err)
		}
		if name != "LUCIDE-LICENSE.txt" {
			want = rename.ReplaceAll(want, []byte("umlaut"))
		}
		got, err := assets.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("vendored %s: %v", name, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from the reference: run task ui:assets to refresh it", name)
		}
	}
}
