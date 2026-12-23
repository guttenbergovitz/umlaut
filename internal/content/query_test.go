package content_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// seedArticles creates n articles with rating 1..n and statuses cycling through the model.
func seedArticles(t *testing.T, svc *content.Service, n int) []content.Record {
	t.Helper()
	statuses := []string{"draft", "review", "approved"}
	var out []content.Record
	for i := 1; i <= n; i++ {
		rec, err := svc.Create(context.Background(), "articles", map[string]any{
			"title":  fmt.Sprintf("article %d", i),
			"rating": float64(i),
			"status": statuses[i%3],
		})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, rec)
	}
	return out
}

func TestListPage_FiltersByADeclaredPattern(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 6)
	page, err := svc.ListPage(context.Background(), "articles", false, content.ListQuery{
		Pattern: "by_status",
		Equal:   map[string]string{"status": "approved"},
	})
	if err != nil {
		t.Fatalf("ListPage error = %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("filtered to %d items, want 2", len(page.Items))
	}
	for _, rec := range page.Items {
		if rec.Data["status"] != "approved" {
			t.Fatalf("filter let through %v", rec.Data["status"])
		}
	}
}

func TestListPage_PatternSetsTheOrderAndDirection(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 4)
	page, err := svc.ListPage(context.Background(), "articles", false, content.ListQuery{Pattern: "by_rating"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) < 2 || page.Items[0].Data["rating"].(float64) <= page.Items[1].Data["rating"].(float64) {
		t.Fatalf("by_rating is declared desc, got %v", page.Items)
	}
}

func TestListPage_WalksEveryRecordOnceAcrossPages(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 5)
	seen := map[string]bool{}
	cursor := ""
	for range 10 {
		page, err := svc.ListPage(context.Background(), "articles", false, content.ListQuery{Pattern: "all", Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, rec := range page.Items {
			if seen[rec.ID] {
				t.Fatalf("record %s appeared twice", rec.ID)
			}
			seen[rec.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(seen) != 5 {
		t.Fatalf("walked %d records, want 5", len(seen))
	}
}

func TestListPage_PublicPagesCountOnlyPublishedRecords(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	recs := seedArticles(t, svc, 3)
	for _, rec := range recs[:2] {
		if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.ListPage(ctx, "articles", true, content.ListQuery{Pattern: "all", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("public first page = %+v, want one record and a cursor", page)
	}
	next, _ := svc.ListPage(ctx, "articles", true, content.ListQuery{Pattern: "all", Limit: 1, Cursor: page.NextCursor})
	if len(next.Items) != 1 || next.NextCursor != "" {
		t.Fatalf("public second page = %+v, want the last published record", next)
	}
}

func TestListPage_RefusesUndeclaredReadsAndBadInput(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 2)
	cases := map[string]content.ListQuery{
		"no pattern":           {},
		"undeclared pattern":   {Pattern: "by_title"},
		"unknown filter field": {Pattern: "by_status", Equal: map[string]string{"status": "draft", "title": "x"}},
		"missing filter value": {Pattern: "by_status"},
		"bad filter value":     {Pattern: "by_status", Equal: map[string]string{"status": "archived"}},
		"limit over the max":   {Pattern: "all", Limit: 500},
		"bad cursor":           {Pattern: "all", Cursor: "not-a-cursor!!"},
	}
	for name, q := range cases {
		_, err := svc.ListPage(context.Background(), "articles", false, q)
		var qerr *content.QueryError
		if !errors.As(err, &qerr) {
			t.Errorf("%s: error = %v, want QueryError", name, err)
		}
	}
}
