package content_test

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func TestListPage_SearchMatchesTextIgnoringCase(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	for _, title := range []string{"Alpha beta", "gamma", "ALPHAbet two"} {
		if _, err := svc.Create(ctx, "articles", map[string]any{"title": title}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.ListPage(ctx, "articles", false, content.ListQuery{Search: "alpha"})
	if err != nil {
		t.Fatalf("ListPage error = %v", err)
	}
	if len(page.Items) != 2 {
		t.Errorf("search alpha = %d records, want 2", len(page.Items))
	}
}

func TestListPage_SearchOnlyReadsTheFieldsGiven(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "Public", "summary": "secret note"}); err != nil {
		t.Fatal(err)
	}
	// A viewer who may not see summary must not find the record by a word in it.
	page, err := svc.ListPage(ctx, "articles", false, content.ListQuery{Search: "secret", SearchFields: []string{"title"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 {
		t.Errorf("search read a field outside SearchFields: %d records", len(page.Items))
	}
}

func TestListPage_EmptySearchFieldsMatchNothing(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "Visible text"}); err != nil {
		t.Fatal(err)
	}
	// An empty, non-nil list names no field, so nothing can match. Nil would mean all text fields.
	page, err := svc.ListPage(ctx, "articles", false, content.ListQuery{Search: "visible", SearchFields: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 {
		t.Errorf("an empty SearchFields matched %d records", len(page.Items))
	}
}
