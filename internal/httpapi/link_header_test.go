package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestList_EmitsRFC8288LinkNextHeader(t *testing.T) {
	h := newServer(t)
	for _, title := range []string{"One", "Two", "Three"} {
		rec := do(t, h, "POST", "/api/v1/articles", `{"title":"`+title+`"}`, token)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s = %d", title, rec.Code)
		}
	}

	first := do(t, h, "GET", "/api/v1/articles?pattern=all&limit=2", "", token)
	if first.Code != http.StatusOK {
		t.Fatalf("first page = %d", first.Code)
	}
	link := first.Header().Get("Link")
	if !strings.HasPrefix(link, `</api/v1/articles?`) || !strings.HasSuffix(link, `>; rel="next"`) {
		t.Fatalf("first page Link = %q, want RFC 8288 next link", link)
	}
	nextPath := strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`)
	if !strings.Contains(nextPath, "pattern=all") || !strings.Contains(nextPath, "limit=2") || !strings.Contains(nextPath, "cursor=") {
		t.Fatalf("next link URI = %q, want preserved pattern, limit and cursor", nextPath)
	}

	last := do(t, h, "GET", nextPath, "", token)
	if last.Code != http.StatusOK {
		t.Fatalf("last page = %d", last.Code)
	}
	if got := last.Header().Get("Link"); got != "" {
		t.Fatalf("last page Link = %q, want empty", got)
	}
}
