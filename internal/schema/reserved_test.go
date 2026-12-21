package schema_test

import (
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestLoad_RefusesNamesReservedForAdminPaths(t *testing.T) {
	for _, name := range []string{"assets", "audit", "login", "logout", "users", "roles"} {
		src := "collections:\n  " + name + ":\n    fields:\n      title: {type: text}\n"
		_, err := schema.Load([]byte(src))
		if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("collection %q: err = %v, want a reserved-name error", name, err)
		}
	}
}

func TestLoad_AcceptsNamesNextToReservedOnes(t *testing.T) {
	src := "collections:\n  articles-admin:\n    fields:\n      title: {type: text}\n"
	if _, err := schema.Load([]byte(src)); err != nil {
		t.Fatalf("articles-admin: %v", err)
	}
}
