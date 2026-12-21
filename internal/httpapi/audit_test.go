package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestAudit_RecordsRoleChangesAndRateLimitedLogins(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"reviewer","name":"Reviewer"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	for i := 0; i < 11; i++ {
		do(t, h, "POST", "/api/v1/auth/token", `{"login":"root","password":"wrong password here"}`, "")
	}
	rec := do(t, h, "GET", "/api/v1/audit", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("audit = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"role.create", "login.rate_limited"} {
		if !strings.Contains(body, want) {
			t.Fatalf("audit lacks %s: %s", want, body)
		}
	}
	if strings.Contains(body, "wrong password here") {
		t.Fatal("a password reached the audit log")
	}
	ed, _ := tokenFor(t, ids, admin, "ed-audit", "editor")
	if rec := do(t, h, "GET", "/api/v1/audit", "", ed); rec.Code != http.StatusForbidden {
		t.Fatalf("editor audit = %d, want 403", rec.Code)
	}
}
