package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// uploadedID uploads a PNG as root and returns the new record's id.
func uploadedID(t *testing.T, e env, cookie *http.Cookie) string {
	t.Helper()
	csrf := csrfOf(t, e, cookie)
	rec := upload(t, e, cookie, map[string]string{"csrf_token": csrf, "title": "Logo"}, "logo.png", pngFile(t))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d", rec.Code)
	}
	return strings.TrimPrefix(rec.Header().Get("Location"), "/admin/media/")
}

// Editors see their media's files, drafts included, privately (ADR 0029).
func TestMediaFile_EditorSeesADraftPrivately(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	if _, err := e.svc.Unpublish(context.Background(), schema.MediaType, id); err != nil {
		t.Fatal(err)
	}
	got := e.do(t, "GET", "/admin/media/"+id+"/original.png", nil, cookie)
	if got.Code != http.StatusOK || got.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("draft original = %d, Cache-Control %q; want 200 private", got.Code, got.Header().Get("Cache-Control"))
	}
}

func TestMediaFile_NeedsASession(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	if got := e.do(t, "GET", "/admin/media/"+id+"/original.png", nil, nil); got.Code != http.StatusSeeOther {
		t.Fatalf("without a session = %d, want the sign-in redirect", got.Code)
	}
}

func TestMediaFile_WithoutReadRightIsForbidden(t *testing.T) {
	e := newMediaEnv(t)
	ctx := context.Background()
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	if _, err := e.ids.CreateRole(ctx, e.root, "nothing", "Nothing", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "nb1", password, "nothing"); err != nil {
		t.Fatal(err)
	}
	other := signIn(t, e, "nb1")
	if got := e.do(t, "GET", "/admin/media/"+id+"/original.png", nil, other); got.Code != http.StatusForbidden {
		t.Fatalf("without read = %d, want 403", got.Code)
	}
}

func TestMediaFile_OwnScopeHidesOtherPeoplesFiles(t *testing.T) {
	e := newMediaEnv(t)
	ctx := context.Background()
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	if _, err := e.ids.CreateRole(ctx, e.root, "own", "Own", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.ids.SetGrant(ctx, e.root, "own", schema.MediaType, identity.ActionRead, identity.ScopeOwn); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ids.CreateUser(ctx, e.root, "ow1", password, "own"); err != nil {
		t.Fatal(err)
	}
	other := signIn(t, e, "ow1")
	if got := e.do(t, "GET", "/admin/media/"+id+"/original.png", nil, other); got.Code != http.StatusNotFound {
		t.Fatalf("someone else's file under own scope = %d, want 404", got.Code)
	}
}
