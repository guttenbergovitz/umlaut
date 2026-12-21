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

// listItems reads a list as the admin, so drafts are included.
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
	items, next := listItems(t, h, "limit=2")
	if len(items) != 2 || next == nil {
		t.Fatalf("first page = %d items, next_cursor %v; want 2 and a cursor", len(items), next)
	}
	more, last := listItems(t, h, "limit=2&cursor="+url.QueryEscape(next.(string)))
	if len(more) != 1 || last != nil {
		t.Fatalf("last page = %d items, next_cursor %v; want 1 and null", len(more), last)
	}
}

func TestList_FiltersByAFieldValue(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 1, 2)
	do(t, h, "POST", "/api/v1/articles", `{"title":"draft","status":"draft"}`, token)
	items, _ := listItems(t, h, "filter[status]=approved")
	if len(items) != 2 {
		t.Fatalf("filter returned %d items, want 2", len(items))
	}
}

func TestList_SortsDescendingWithAMinusPrefix(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 2, 9, 4)
	items, _ := listItems(t, h, "sort=-rating")
	first := items[0].(map[string]any)["data"].(map[string]any)["rating"]
	if first != 9.0 {
		t.Fatalf("first item rating = %v, want 9", first)
	}
}

func TestList_RefusesBadQueryParameters(t *testing.T) {
	h := newServer(t)
	seedRatings(t, h, 1)
	for _, q := range []string{
		"limit=0",
		"limit=abc",
		"limit=500",
		"sort=nope",
		"filter[nope]=x",
		"filter[rating]=many",
		"cursor=%%%",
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
	rec := do(t, h, "GET", "/api/v1/articles?limit=10", "", "")
	items := decode(t, rec)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("public list = %d items, want 1 published", len(items))
	}
}

func TestList_ProblemsAreReportedInAStableOrder(t *testing.T) {
	h := newServer(t)
	want := []string{"filter[alpha]", "filter[beta]", "filter[gamma]"}
	for i := 0; i < 20; i++ {
		rec := do(t, h, "GET", "/api/v1/articles?filter[gamma]=x&filter[alpha]=x&filter[beta]=x", "", "")
		fields, _ := decode(t, rec)["fields"].([]any)
		if len(fields) != len(want) {
			t.Fatalf("got %d problems, want %d", len(fields), len(want))
		}
		for j, f := range fields {
			if got := f.(map[string]any)["field"]; got != want[j] {
				t.Fatalf("run %d: problem %d = %v, want %s (order must not depend on map iteration)", i, j, got, want[j])
			}
		}
	}
}
