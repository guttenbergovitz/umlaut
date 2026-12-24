package httpapi

import (
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const previewSecret = "0123456789abcdef0123456789abcdef-preview"

func newPreviewServer(t *testing.T, secret []byte) http.Handler {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return NewHandlerWithIdentity(svc, nil, token, PreviewSecret(secret))
}

// draftArticle creates one draft article through the admin token and returns its id.
func draftArticle(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := do(t, h, "POST", "/api/v1/articles", `{"title":"Draft title"}`, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create draft = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	return decode(t, rec)["id"].(string)
}

func issueToken(t *testing.T, h http.Handler, id string) string {
	t.Helper()
	rec := do(t, h, "POST", "/api/v1/articles/"+id+"/preview-token", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("mint preview token = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	return decode(t, rec)["token"].(string)
}

func TestPreview_TokenShowsTheDraftWithoutCredentials(t *testing.T) {
	h := newPreviewServer(t, []byte(previewSecret))
	id := draftArticle(t, h)

	// The draft is not public.
	if rec := do(t, h, "GET", "/api/v1/articles/"+id, "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("public read of a draft = %d, want 404", rec.Code)
	}
	tok := issueToken(t, h, id)
	rec := do(t, h, "GET", "/api/v1/articles/"+id+"/preview?token="+url.QueryEscape(tok), "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("preview with a valid token = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if data := decode(t, rec)["data"].(map[string]any); data["title"] != "Draft title" {
		t.Fatalf("preview data = %v", data)
	}
}

func TestPreview_RefusesBadTokensAndOtherRecords(t *testing.T) {
	h := newPreviewServer(t, []byte(previewSecret))
	id := draftArticle(t, h)
	other := draftArticle(t, h)
	tok := issueToken(t, h, id)

	if rec := do(t, h, "GET", "/api/v1/articles/"+id+"/preview?token=bogus", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("malformed token = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles/"+id+"/preview", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles/"+other+"/preview?token="+url.QueryEscape(tok), "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("token for another record = %d, want 403", rec.Code)
	}
}

func TestPreview_MintNeedsReadRightsAndTheRecord(t *testing.T) {
	h := newPreviewServer(t, []byte(previewSecret))
	id := draftArticle(t, h)
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/preview-token", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous mint = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/articles/missing/preview-token", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("mint for a missing record = %d, want 404", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/v1/articles/"+id, "", token); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/preview-token", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("mint for a deleted record = %d, want 404", rec.Code)
	}
}

func TestPreview_OffWithoutASecret(t *testing.T) {
	h := newPreviewServer(t, nil)
	id := draftArticle(t, h)
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/preview-token", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("mint without a secret = %d, want 404", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles/"+id+"/preview?token=x", "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("preview without a secret = %d, want 404", rec.Code)
	}
}
