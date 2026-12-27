package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The signet is copied into several files. They must all draw the shapes of the original.
func TestSignetCopiesMatchTheOriginal(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "'", `"`)
	}
	paths := regexp.MustCompile(` d="[^"]+"`).FindAllString(read("../../documentation/brand/umlaut-signet.svg"), -1)
	if len(paths) == 0 {
		t.Fatal("no shapes in the original")
	}
	for _, copied := range []string{"brand.go", "assets/favicon.svg", "../../site/static/favicon.svg",
		"../../site/layouts/partials/signet.html", "../../documentation/brand/umlaut-mark-light.svg",
		"../../documentation/brand/umlaut-mark-dark.svg"} {
		content := read(copied)
		for _, p := range paths {
			if !strings.Contains(content, p) {
				t.Errorf("%s does not draw %.30s", copied, p)
			}
		}
	}
}
