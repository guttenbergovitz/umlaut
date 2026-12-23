package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

func seedRatings(t *testing.T, h http.Handler, ratings ...int) []string {
	t.Helper()
	var ids []string
	for _, r := range ratings {
		body := fmt.Sprintf(`{"title":"t%d","rating":%d,"status":"approved"}`, r, r)
		rec := decode(t, do(t, h, "POST", "/api/v1/articles", body, token))
		ids = append(ids, rec["id"].(string))
	}
	return ids
}

// listItems reads a list as the admin, so drafts are included. The query must name a pattern (ADR 0052).
func listItems(t *testing.T, h http.Handler, query string) (items []any, next any) {
	t.Helper()
	rec := do(t, h, "GET", "/api/v1/articles?"+query, "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ?%s = %d; body=%s", query, rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	return body["items"].([]any), body["next_cursor"]
}

func TestList_PagesWithANextCursor(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 1, 2, 3)
	items, next := listItems(t, h, "pattern=all&limit=2")
	if len(items) != 2 || next == nil {
		t.Fatalf("first page = %d items, next_cursor %v; want 2 and a cursor", len(items), next)
	}
	more, last := listItems(t, h, "pattern=all&limit=2&cursor="+url.QueryEscape(next.(string)))
	if len(more) != 1 || last != nil {
		t.Fatalf("last page = %d items, next_cursor %v; want 1 and null", len(more), last)
	}
}

func TestList_PatternFiltersByItsDeclaredField(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 1, 2)
	do(t, h, "POST", "/api/v1/articles", `{"title":"draft","status":"draft"}`, token)
	items, _ := listItems(t, h, "pattern=by_status&status=approved")
	if len(items) != 2 {
		t.Fatalf("by_status returned %d items, want 2", len(items))
	}
}

func TestList_PatternSetsTheOrder(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 2, 9, 4)
	items, _ := listItems(t, h, "pattern=by_rating")
	first := items[0].(map[string]any)["data"].(map[string]any)["rating"]
	if first != 9.0 {
		t.Fatalf("by_rating first item rating = %v, want 9 (declared desc)", first)
	}
}

func TestList_RefusesUndeclaredAndBadQueries(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 1)
	for _, q := range []string{
		"",                                       // no pattern
		"pattern=nope",                           // undeclared pattern
		"pattern=all&limit=0",                    // bad limit
		"pattern=all&limit=abc",                  // not a number
		"pattern=all&limit=500",                  // over the maximum
		"pattern=all&cursor=%%%",                 // bad cursor
		"pattern=by_status",                      // equality field missing
		"pattern=by_status&status=archived",      // value the field cannot hold
		"pattern=by_status&status=draft&title=x", // not a field of the pattern
		"pattern=all&sort=title",                 // free sort is not a parameter any more
		"pattern=all&filter[rating]=1",           // free filter is not a parameter any more
		"pattern=all&q=t1",                       // free search is not a parameter any more
	} {
		rec := do(t, h, "GET", "/api/v1/articles?"+q, "", "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET ?%s = %d, want 400", q, rec.Code)
		}
	}
}

func TestList_PublicReadsPageOnlyPublishedRecords(t *testing.T) {
	h := newServer(t)
	ids := seedRatings(t, h, 1, 2)
	do(t, h, "POST", "/api/v1/articles/"+ids[0]+"/publish", "", token)
	rec := do(t, h, "GET", "/api/v1/articles?pattern=all&limit=10", "", "")
	items := decode(t, rec)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("public list = %d items, want 1 published", len(items))
	}
}

func TestList_ProblemsAreReportedInAStableOrder(t *testing.T) {
	h := newServer(t)
	want := []string{"alpha", "beta", "gamma"}
	for i := 0; i < 20; i++ {
		rec := do(t, h, "GET", "/api/v1/articles?pattern=by_status&gamma=x&alpha=x&beta=x", "", "")
		fields, _ := decode(t, rec)["fields"].([]any)
		if len(fields) < len(want) {
			t.Fatalf("got %d problems, want at least %d", len(fields), len(want))
		}
		for j, name := range want {
			if got := fields[j].(map[string]any)["field"]; got != name {
				t.Fatalf("run %d: problem %d = %v, want %s (order must not depend on map iteration)", i, j, got, name)
			}
		}
	}
}
