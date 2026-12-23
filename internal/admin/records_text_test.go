package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

// TestRecords_TextSearchIsNotOffered: a list has no text search; q is ignored (ADR 0052).
func TestRecords_TextSearchIsNotOffered(t *testing.T) {
	e := newEnv(t)
	seedArticle(t, e, "Beta news", true)
	seedArticle(t, e, "Other story", true)
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/articles?pattern=all&q=beta", nil, cookie).Body.String()
	if !strings.Contains(body, "Beta news") || !strings.Contains(body, "Other story") {
		t.Errorf("q narrowed the list; lists have no text search")
	}
	if strings.Contains(body, `name="q"`) {
		t.Errorf("the search box is still offered")
	}
	if !strings.Contains(body, `value="by_title"`) || !strings.Contains(body, `value="by_secret"`) {
		t.Errorf("the pattern choice does not offer the declared patterns")
	}
}

func TestRecordsFilter_BlankFieldsAreNoFilter(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	if _, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Blank filter"}); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	q := url.Values{"pattern": {"all"}, "f.featured": {""}, "f.publish_on": {""}, "f.rating": {""}, "f.status": {""}}
	rec := e.do(t, "GET", "/admin/articles?"+q.Encode(), nil, cookie)
	if rec.Code != 200 {
		t.Fatalf("blank filter fields = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Blank filter") {
		t.Errorf("blank filter fields hid the matching record")
	}
	if strings.Contains(rec.Body.String(), "expected boolean") || strings.Contains(rec.Body.String(), "expected a date") {
		t.Errorf("blank filter fields were validated as values")
	}
}
