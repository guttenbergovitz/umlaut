package admin_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 test helper
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	pwhash "github.com/guttenbergovitz/umlaut/internal/identity/password"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// totpNow is an RFC 6238 code for a base32 secret now.
func totpNow(t *testing.T, secret string) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, raw)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff%1000000)
}

// envWithTOTPKey is newEnv with a second-factor key, so set-up can succeed.
func envWithTOTPKey(t *testing.T) env {
	t.Helper()
	repo := memory.New()
	ids := identity.NewService(repo, identity.WithPasswordCost(pwhash.Minimal()),
		identity.WithTOTPKey(bytes.Repeat([]byte{5}, 32)))
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte("collections:\n  articles:\n    label: title\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return env{h: admin.New(ids, svc, nil), repo: repo, ids: ids, svc: svc, root: root}
}

var secretInPage = regexp.MustCompile(`data-totp-secret="([A-Z2-7]+)"`)

func TestAccount_SecondFactorSetUpWithoutKeyIsRefused(t *testing.T) {
	e := newEnv(t)
	cookie := signIn(t, e, "root")
	csrf := accountCSRF(t, e, cookie)
	rec := e.do(t, "POST", "/admin/account/totp/enrol", url.Values{"csrf_token": {csrf}}, cookie)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "UMLAUT_TOTP_KEY") {
		t.Fatalf("set-up without key = %d, want 422 naming UMLAUT_TOTP_KEY", rec.Code)
	}
}

func TestAccount_SecondFactorSetUpAndConfirm(t *testing.T) {
	e := envWithTOTPKey(t)
	cookie := signIn(t, e, "root")
	csrf := accountCSRF(t, e, cookie)

	enrol := e.do(t, "POST", "/admin/account/totp/enrol", url.Values{"csrf_token": {csrf}}, cookie)
	m := secretInPage.FindStringSubmatch(enrol.Body.String())
	if enrol.Code != http.StatusOK || m == nil {
		t.Fatalf("set-up = %d, page has no secret", enrol.Code)
	}
	if got := enrol.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("set-up Cache-Control = %q, want no-store", got)
	}
	secret := m[1]

	if bad := e.do(t, "POST", "/admin/account/totp/confirm", url.Values{"csrf_token": {csrf}, "code": {"000000"}}, cookie); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong confirm = %d, want 422", bad.Code)
	}
	ok := e.do(t, "POST", "/admin/account/totp/confirm", url.Values{"csrf_token": {csrf}, "code": {totpNow(t, secret)}}, cookie)
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), "Save these recovery codes") {
		t.Fatalf("confirm = %d, want the recovery codes once", ok.Code)
	}
	if got := ok.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("confirm Cache-Control = %q, want no-store", got)
	}
	after := e.do(t, "GET", "/admin/account", nil, cookie)
	if !strings.Contains(after.Body.String(), "asks for a code") || strings.Contains(after.Body.String(), "Save these recovery codes") {
		t.Fatal("account page after confirm should show the factor on and no codes")
	}
	if strings.Contains(after.Body.String(), secret) {
		t.Fatal("the secret is shown again after the set-up response")
	}
}
