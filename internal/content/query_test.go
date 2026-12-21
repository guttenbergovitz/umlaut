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

func TestListPage_FiltersByEquality(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 6)
	page, err := svc.ListPage(context.Background(), "articles", false, content.ListQuery{
		Filter: map[string]string{"status": "approved"},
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

func TestListPage_SortsByNumberInBothDirections(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 4)
	asc, _ := svc.ListPage(context.Background(), "articles", false, content.ListQuery{Sort: "rating"})
	desc, _ := svc.ListPage(context.Background(), "articles", false, content.ListQuery{Sort: "rating", Desc: true})
	if asc.Items[0].Data["rating"] != 1.0 || asc.Items[3].Data["rating"] != 4.0 {
		t.Fatalf("ascending order wrong: first %v, last %v", asc.Items[0].Data["rating"], asc.Items[3].Data["rating"])
	}
	if desc.Items[0].Data["rating"] != 4.0 || desc.Items[3].Data["rating"] != 1.0 {
		t.Fatalf("descending order wrong: first %v, last %v", desc.Items[0].Data["rating"], desc.Items[3].Data["rating"])
	}
}

func TestListPage_WalksEveryRecordOnceAcrossPages(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 5)
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	for {
		page, err := svc.ListPage(context.Background(), "articles", false, content.ListQuery{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatalf("page %d error = %v", pages+1, err)
		}
		pages++
		for _, rec := range page.Items {
			if seen[rec.ID] {
				t.Fatalf("record %s returned twice", rec.ID)
			}
			seen[rec.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
		if pages > 10 {
			t.Fatal("paging did not end")
		}
	}
	if len(seen) != 5 || pages != 3 {
		t.Fatalf("saw %d records in %d pages, want 5 in 3", len(seen), pages)
	}
}

func TestListPage_PublicPagesCountOnlyPublishedRecords(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	recs := seedArticles(t, svc, 4)
	for _, i := range []int{0, 2} {
		if _, err := svc.Publish(ctx, "articles", recs[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.ListPage(ctx, "articles", true, content.ListQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("first public page = %d items, next %q; want 1 item and a cursor", len(page.Items), page.NextCursor)
	}
	next, _ := svc.ListPage(ctx, "articles", true, content.ListQuery{Limit: 1, Cursor: page.NextCursor})
	if len(next.Items) != 1 || next.NextCursor != "" {
		t.Fatalf("second public page = %d items, next %q; want the last published record", len(next.Items), next.NextCursor)
	}
}

func TestListPage_RefusesUnknownFieldsAndBadCursors(t *testing.T) {
	svc := newLifecycleService(t)
	seedArticles(t, svc, 2)
	cases := map[string]content.ListQuery{
		"unknown filter": {Filter: map[string]string{"nope": "x"}},
		"unknown sort":   {Sort: "nope"},
		"bad limit":      {Limit: 500},
		"bad cursor":     {Cursor: "not-a-cursor!!"},
		"bad filter val": {Filter: map[string]string{"status": "archived"}},
	}
	for name, q := range cases {
		_, err := svc.ListPage(context.Background(), "articles", false, q)
		var qerr *content.QueryError
		if !errors.As(err, &qerr) {
			t.Errorf("%s: error = %v, want QueryError", name, err)
		}
	}
}
