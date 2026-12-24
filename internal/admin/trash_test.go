package admin_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAdmin_TrashListRestoreAndPurge(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	id := draftID(t, e)
	csrf := publishPage(t, e, cookie, id)

	// Move record to trash.
	res := e.do(t, "POST", "/admin/articles/"+id+"/trash", url.Values{"csrf_token": {csrf}}, cookie)
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/admin/articles/trash" {
		t.Fatalf("trash POST = %d %q, want 303 /admin/articles/trash", res.Code, res.Header().Get("Location"))
	}

	// Trash page shows the record.
	page := e.do(t, "GET", "/admin/articles/trash", nil, cookie)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Restore") {
		t.Fatalf("trash page = %d, want 200 containing Restore", page.Code)
	}

	// Restore brings it back as draft and redirects to the record editor.
	restored := e.do(t, "POST", "/admin/articles/"+id+"/untrash", url.Values{"csrf_token": {csrf}}, cookie)
	if restored.Code != http.StatusSeeOther || restored.Header().Get("Location") != "/admin/articles/"+id {
		t.Fatalf("untrash POST = %d %q, want 303 /admin/articles/%s", restored.Code, restored.Header().Get("Location"), id)
	}

	// Trash again, then permanently purge via /delete.
	res = e.do(t, "POST", "/admin/articles/"+id+"/trash", url.Values{"csrf_token": {csrf}}, cookie)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("second trash POST = %d, want 303", res.Code)
	}
	purged := e.do(t, "POST", "/admin/articles/"+id+"/delete", url.Values{"csrf_token": {csrf}}, cookie)
	if purged.Code != http.StatusSeeOther {
		t.Fatalf("purge POST = %d, want 303", purged.Code)
	}
	empty := e.do(t, "GET", "/admin/articles/trash", nil, cookie)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), "Trash is empty.") {
		t.Fatalf("trash page after purge = %d, want empty state", empty.Code)
	}
}
