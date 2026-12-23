package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestTokensAdmin_ListHidesValuesAndRevokeWorks(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	ed, edUser := tokenFor(t, ids, admin, "ed-ta", "editor")
	rec := do(t, h, "GET", "/api/v1/users/"+edUser.ID+"/tokens", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list tokens = %d, want 200", rec.Code)
	}
	items := decode(t, rec)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	id := items[0].(map[string]any)["id"].(string)
	if strings.Contains(rec.Body.String(), "hash") || strings.Contains(rec.Body.String(), ed) {
		t.Fatalf("token material in list: %s", rec.Body.String())
	}
	if rec := do(t, h, "DELETE", "/api/v1/tokens/"+id, "", token); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d, want 204", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles?pattern=all", "", ed); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/v1/tokens/nope", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown token = %d, want 404", rec.Code)
	}
	other, _ := tokenFor(t, ids, admin, "ed-ta2", "editor")
	if rec := do(t, h, "GET", "/api/v1/users/"+edUser.ID+"/tokens", "", other); rec.Code != http.StatusForbidden {
		t.Fatalf("editor lists tokens = %d, want 403", rec.Code)
	}
}
