package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
)

type outbox chan string

func (o outbox) Send(_ context.Context, to []string, _, body string) error {
	o <- strings.Join(to, ",") + "\n" + body
	return nil
}

func send(t *testing.T, h http.Handler, method, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Host = "attacker.example"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPasswordReset_MailsALinkToThePublicAddressAndAnswersAlike(t *testing.T) {
	ctx := context.Background()
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(ctx, "root", "a long enough passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if err = ids.SetEmail(ctx, root, root.ID, "root@example.org"); err != nil {
		t.Fatal(err)
	}
	mails := make(outbox, 4)
	h := admin.New(ids, nil, nil, admin.WithPasswordReset(mails, "https://cms.example.org/"))

	if page := send(t, h, http.MethodGet, "/admin/login", nil); !strings.Contains(page.Body.String(), "/admin/password-reset") {
		t.Error("the sign-in page has no way to the reset")
	}
	unknown := send(t, h, http.MethodPost, "/admin/password-reset", url.Values{"login": {"nobody"}})
	known := send(t, h, http.MethodPost, "/admin/password-reset", url.Values{"login": {"root"}})
	if unknown.Code != http.StatusOK || unknown.Body.String() != known.Body.String() {
		t.Errorf("answers differ: %d %d", unknown.Code, known.Code)
	}
	var mail string
	select {
	case mail = <-mails:
	case <-time.After(5 * time.Second):
		t.Fatal("no mail")
	}
	if !strings.HasPrefix(mail, "root@example.org\n") {
		t.Fatalf("to: %s", mail)
	}
	_, rest, found := strings.Cut(mail, "https://cms.example.org/admin/password-reset/confirm?token=")
	if !found || strings.Contains(mail, "attacker") {
		t.Fatalf("link: %s", mail)
	}
	token, _, _ := strings.Cut(rest, "\n")

	form := send(t, h, http.MethodGet, "/admin/password-reset/confirm?token="+token, nil)
	if form.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(form.Body.String(), token) {
		t.Error("confirm form")
	}
	const next = "a brand new passphrase"
	if rec := send(t, h, http.MethodPost, "/admin/password-reset/confirm", url.Values{"token": {token}, "new": {next}}); rec.Code != http.StatusOK {
		t.Fatalf("confirm = %d", rec.Code)
	}
	if _, err = ids.SignIn(ctx, "root", next); err != nil {
		t.Fatal(err)
	}
	if rec := send(t, h, http.MethodPost, "/admin/password-reset/confirm", url.Values{"token": {token}, "new": {next}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("used link = %d", rec.Code)
	}
}

func TestPasswordReset_IsOffWithoutMail(t *testing.T) {
	h := admin.New(identitytest.Service(memory.New()), nil, nil)
	if page := send(t, h, http.MethodGet, "/admin/login", nil); strings.Contains(page.Body.String(), "password-reset") {
		t.Error("the link is shown")
	}
}
