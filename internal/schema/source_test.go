package schema

import (
	"strings"
	"testing"
)

func TestDefinitions_KeepsWhatTheAuthorWrote(t *testing.T) {
	got := Definitions([]byte("collections:\n  pages:\n    # the site\n    name: Pages\n    fields:\n      b: {type: text}\n      a: {type: text}\n"), "collections")["pages"]
	if !strings.HasPrefix(got, "pages:\n") || !strings.Contains(got, "# the site") || strings.Index(got, "b: {") > strings.Index(got, "a: {") {
		t.Fatalf("definition = %q", got)
	}
	if DisplayName("", "łódź") != "Łódź" || DisplayName("Site settings", "settings") != "Site settings" {
		t.Fatal("display name")
	}
}
