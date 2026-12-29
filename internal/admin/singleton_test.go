package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// newSingletonEnv builds an admin over a model with one singleton type, "settings".
func newSingletonEnv(t *testing.T) env {
	t.Helper()
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(`collections:
  settings:
    singleton: true
    label: site_name
    fields:
      site_name: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return env{h: admin.New(ids, svc, nil), ids: ids, svc: svc, root: root}
}

func TestSingleton_ListWithoutRecordGoesToTheCreateForm(t *testing.T) {
	e := newSingletonEnv(t)
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/settings", nil, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/settings/new" {
		t.Fatalf("list before first save = %d to %q, want 303 to the create form", got.Code, got.Header().Get("Location"))
	}
}

// The create form must not redirect to itself while the record does not exist.
func TestSingleton_FirstRecordIsCreatedInThePanel(t *testing.T) {
	e := newSingletonEnv(t)
	cookie := signIn(t, e, "root")
	form := e.do(t, "GET", "/admin/settings/new", nil, cookie)
	if form.Code != http.StatusOK {
		t.Fatalf("create form = %d to %q, want 200", form.Code, form.Header().Get("Location"))
	}
	got := e.do(t, "POST", "/admin/settings/new", url.Values{"csrf_token": {csrfFrom(t, form.Body.String())}, "site_name": {"Umlaut"}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("create = %d: %s", got.Code, got.Body.String())
	}
}

func TestSingleton_ListWithRecordGoesToTheRecord(t *testing.T) {
	e := newSingletonEnv(t)
	rec, err := e.svc.Create(context.Background(), "settings", map[string]any{"site_name": "Umlaut"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/settings", nil, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/settings/"+rec.ID {
		t.Fatalf("list with record = %d to %q, want 303 to the record", got.Code, got.Header().Get("Location"))
	}
}

func TestSingleton_NewFormGoesToTheExistingRecord(t *testing.T) {
	e := newSingletonEnv(t)
	rec, err := e.svc.Create(context.Background(), "settings", map[string]any{"site_name": "Umlaut"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/settings/new", nil, cookie)
	if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/admin/settings/"+rec.ID {
		t.Fatalf("new form with record = %d to %q, want 303 to the record", got.Code, got.Header().Get("Location"))
	}
}

func TestSingleton_SecondCreateIsConflict(t *testing.T) {
	e := newSingletonEnv(t)
	rec, err := e.svc.Create(context.Background(), "settings", map[string]any{"site_name": "Umlaut"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/settings/"+rec.ID, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/settings/new", url.Values{"csrf_token": {csrf}, "site_name": {"Second"}}, cookie)
	if got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "already has its one record") {
		t.Fatalf("second create = %d, want 409 with the reason: %s", got.Code, got.Body.String())
	}
}

func TestSingleton_RecordPageHasNoDeleteOrDuplicate(t *testing.T) {
	e := newSingletonEnv(t)
	rec, err := e.svc.Create(context.Background(), "settings", map[string]any{"site_name": "Umlaut"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	body := e.do(t, "GET", "/admin/settings/"+rec.ID, nil, cookie).Body.String()
	if strings.Contains(body, "/delete") {
		t.Error("singleton page offers delete")
	}
	if strings.Contains(body, "/new?from=") {
		t.Error("singleton page offers duplicate")
	}
	if !strings.Contains(body, "/discard") && !strings.Contains(body, "/publish") {
		t.Error("singleton page lost its publish controls")
	}
}
