package contracttest

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunFields checks the field-rule part of the identity contract (ADR 0078 of the reference).
func RunFields(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("FieldRules_SetReplacesPerRoleTypeAndField", func(t *testing.T) {
		repo := newRepo(t)
		if err := repo.SetFieldRule(ctx, "reviewer", "articles", "summary", identity.FieldHidden); err != nil {
			t.Fatalf("SetFieldRule error = %v", err)
		}
		if err := repo.SetFieldRule(ctx, "reviewer", "articles", "summary", identity.FieldReadOnly); err != nil {
			t.Fatal(err)
		}
		if err := repo.SetFieldRule(ctx, "reviewer", "articles", "title", identity.FieldReadOnly); err != nil {
			t.Fatal(err)
		}
		rules, err := repo.FieldRules(ctx, "reviewer", "articles")
		if err != nil {
			t.Fatal(err)
		}
		if len(rules) != 2 || rules["summary"] != identity.FieldReadOnly || rules["title"] != identity.FieldReadOnly {
			t.Fatalf("rules = %v; want summary and title read-only", rules)
		}
		other, _ := repo.FieldRules(ctx, "reviewer", "pages")
		if len(other) != 0 {
			t.Fatalf("rules leaked to another type: %v", other)
		}
	})
}
