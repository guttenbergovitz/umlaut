package httpapi

import (
	"net/http"
	"testing"
)

func TestSingleton_OnePerTypeAndReadAtItsOwnRoute(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "GET", "/api/v1/settings/singleton", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("empty singleton read = %d, want 404", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/settings", `{"title":"Site"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("first create = %d, want 201", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/settings", `{"title":"Again"}`, token); rec.Code != http.StatusConflict {
		t.Fatalf("second create = %d, want 409", rec.Code)
	}
	rec := do(t, h, "GET", "/api/v1/settings/singleton", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("singleton read = %d, want 200", rec.Code)
	}
	if data := decode(t, rec)["data"].(map[string]any); data["title"] != "Site" {
		t.Fatalf("singleton data = %v", data)
	}
	if rec := do(t, h, "GET", "/api/v1/articles/singleton", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("singleton route on an ordinary type = %d, want 404", rec.Code)
	}
}
