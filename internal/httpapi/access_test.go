package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const accessPassword = "a sufficiently long passphrase"

// newAccessServer returns the API with identity enabled and one bootstrapped administrator.
func newAccessServer(t *testing.T) (http.Handler, *identity.Service, identity.User) {
	t.Helper()
	return newAccessServerWith(t)
}

// newAccessServerWith is newAccessServer with handler options.
func newAccessServerWith(t *testing.T, opts ...Option) (http.Handler, *identity.Service, identity.User) {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	ids := identity.NewService(memory.New())
	admin, err := ids.Bootstrap(context.Background(), "root", accessPassword)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return NewHandlerWithIdentity(svc, ids, token, opts...), ids, admin
}

// tokenFor creates a user with the role and returns their personal token.
func tokenFor(t *testing.T, ids *identity.Service, admin identity.User, login, role string) (string, identity.User) {
	t.Helper()
	ctx := context.Background()
	u, err := ids.CreateUser(ctx, admin, login, accessPassword, role)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ids.IssueToken(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	return plain, u
}

func TestAccess_ViewerCannotWrite(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	viewer, _ := tokenFor(t, ids, admin, "vi", "viewer")
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create status = %d, want 403", rec.Code)
	}
}

func TestAccess_EditorCanCreateUpdateAndPublish(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed", "editor")
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Draft"}`, editor))
	id := created["id"].(string)
	if rec := do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Changed"}`, editor); rec.Code != http.StatusOK {
		t.Fatalf("editor update status = %d, want 200", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", editor); rec.Code != http.StatusOK {
		t.Fatalf("editor publish status = %d, want 200", rec.Code)
	}
}

func TestAccess_ViewerCannotPublish(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed", "editor")
	viewer, _ := tokenFor(t, ids, admin, "vi", "viewer")
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Draft"}`, editor))
	id := created["id"].(string)
	if rec := do(t, h, "POST", "/api/v1/articles/"+id+"/publish", "", viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer publish status = %d, want 403", rec.Code)
	}
}

func TestAccess_DraftsNeedASignedInReadScope(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed", "editor")
	viewer, _ := tokenFor(t, ids, admin, "vi", "viewer")
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Secret draft"}`, editor))
	path := "/api/v1/articles/" + created["id"].(string)
	if rec := do(t, h, "GET", path, "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("anonymous draft read = %d, want 404", rec.Code)
	}
	// As in the reference, a viewer reads drafts: reading includes drafts for signed-in callers.
	if rec := do(t, h, "GET", path, "", viewer); rec.Code != http.StatusOK {
		t.Fatalf("viewer draft read = %d, want 200", rec.Code)
	}
	if rec := do(t, h, "GET", path, "", editor); rec.Code != http.StatusOK {
		t.Fatalf("editor draft read = %d, want 200", rec.Code)
	}
}

func TestAccess_RevokedTokenIsUnauthorised(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed", "editor")
	if err := ids.RevokeOwnToken(context.Background(), editor); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, editor); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token create = %d, want 401", rec.Code)
	}
}

func TestAccess_DisabledUserTokenIsUnauthorised(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, user := tokenFor(t, ids, admin, "ed", "editor")
	if err := ids.SetStatus(context.Background(), admin, user.ID, identity.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, editor); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled user create = %d, want 401", rec.Code)
	}
}

func TestAccess_UnknownBearerIsUnauthorisedEvenForPublicReads(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "GET", "/api/v1/articles", "", "not-a-real-token"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("public read with a bogus token = %d, want 401", rec.Code)
	}
}

func TestAccess_StaticAdminTokenStillWorksAsABridge(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("static admin token create = %d, want 201", rec.Code)
	}
}

func signIn(t *testing.T, h http.Handler, login, pw string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"login":"` + login + `","password":"` + pw + `"}`
	return do(t, h, "POST", "/api/v1/auth/token", body, "")
}

func TestAuthToken_ExchangesLoginForATokenOnce(t *testing.T) {
	h, _, _ := newAccessServer(t)
	rec := signIn(t, h, "root", accessPassword)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sign-in status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	tok, _ := decode(t, rec)["token"].(string)
	if tok == "" {
		t.Fatal("no token in the response")
	}
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, tok); rec.Code != http.StatusCreated {
		t.Fatalf("create with the new token = %d, want 201", rec.Code)
	}
}

func TestAuthToken_WrongPasswordAndUnknownLoginAreUnauthorised(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := signIn(t, h, "root", "wrong wrong wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", rec.Code)
	}
	if rec := signIn(t, h, "nobody", accessPassword); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown login = %d, want 401", rec.Code)
	}
}

func TestAuthToken_WithoutAccountsNothingSignsIn(t *testing.T) {
	h := newServer(t) // no identity service
	if rec := signIn(t, h, "root", accessPassword); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sign-in without accounts = %d, want 401", rec.Code)
	}
}

func TestAccess_CustomRoleHasOnlyWhatIsGranted(t *testing.T) {
	ctx := context.Background()
	h, ids, admin := newAccessServer(t)
	if _, err := ids.CreateRole(ctx, admin, "copywriter", "Copywriter", ""); err != nil {
		t.Fatal(err)
	}
	cw, _ := tokenFor(t, ids, admin, "cw", "copywriter")
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, cw); rec.Code != http.StatusForbidden {
		t.Fatalf("ungranted custom role create = %d, want 403", rec.Code)
	}
	if err := ids.SetGrant(ctx, admin, "copywriter", "articles", identity.ActionCreate, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, cw); rec.Code != http.StatusCreated {
		t.Fatalf("granted custom role create = %d, want 201", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/pages", `{"title":"x"}`, cw); rec.Code == http.StatusCreated {
		t.Fatal("a grant on articles leaked to another type")
	}
}
