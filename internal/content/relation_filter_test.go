package content_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// filteredService has an articles.author relation that accepts only active authors (ADR 0024).
func filteredService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  authors:
    fields:
      name: {type: text, required: true}
      active: {type: boolean}
  articles:
    fields:
      title: {type: text}
      author:
        type: relation
        to: authors
        filter: {active: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestRelationFilter_RefusesAChoiceThatDoesNotMatch(t *testing.T) {
	ctx := context.Background()
	svc := filteredService(t)
	inactive, err := svc.Create(ctx, "authors", map[string]any{"name": "Old", "active": false})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(ctx, "articles", map[string]any{"title": "T", "author": inactive.ID})
	var verr *content.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("create with inactive author = %v, want a validation error", err)
	}
}

func TestRelationFilter_AcceptsAMatchingChoice(t *testing.T) {
	ctx := context.Background()
	svc := filteredService(t)
	active, err := svc.Create(ctx, "authors", map[string]any{"name": "New", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "T", "author": active.ID}); err != nil {
		t.Fatalf("create with active author = %v", err)
	}
}

func TestOptions_FilterKeepsOnlyMatchingRecords(t *testing.T) {
	ctx := context.Background()
	svc := filteredService(t)
	for name, active := range map[string]bool{"Ana": true, "Ben": false, "Cara": true} {
		if _, err := svc.Create(ctx, "authors", map[string]any{"name": name, "active": active}); err != nil {
			t.Fatal(err)
		}
	}
	opts, err := svc.Options(ctx, "authors", content.OptionQuery{Pattern: "all", Filter: map[string]any{"active": true}})
	if err != nil {
		t.Fatal(err)
	}
	got := labelsOf(opts)
	slices.Sort(got)
	if len(got) != 2 || got[0] != "Ana" || got[1] != "Cara" {
		t.Errorf("filtered labels = %v, want [Ana Cara]", got)
	}
}
