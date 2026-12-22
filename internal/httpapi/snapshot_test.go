package httpapi

import "testing"

// A public reader sees the published version of a record while the editor works on a draft
// (ADR 0050). Reads by a token that may read drafts see the draft.
func TestSnapshot_PublicReadsKeepThePublishedVersion(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-snap", "editor")

	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"First"}`, editor))
	id, _ := created["id"].(string)
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", editor); rec.Code != 200 {
		t.Fatalf("publish = %d, body %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Second"}`, editor); rec.Code != 200 {
		t.Fatalf("update = %d, body %s", rec.Code, rec.Body.String())
	}

	public := decode(t, do(t, h, "GET", "/api/v1/articles/"+id, "", ""))
	if data, _ := public["data"].(map[string]any); data["title"] != "First" {
		t.Errorf("public read title = %v, want the published First", data["title"])
	}
	draft := decode(t, do(t, h, "GET", "/api/v1/articles/"+id, "", editor))
	if data, _ := draft["data"].(map[string]any); data["title"] != "Second" {
		t.Errorf("draft read title = %v, want Second", data["title"])
	}
}
