package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 test helper
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/identity/password"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"os"
)

// totpAt is an RFC 6238 code for a base32 secret at a time.
func totpAt(t *testing.T, secretB32 string, at time.Time) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretB32)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, raw)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff%1000000)
}

// secondFactorServer is the API with an administrator whose second factor is confirmed 60 s ago.
func secondFactorServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	ids := identity.NewService(memory.New(), identity.WithPasswordCost(password.Minimal()),
		identity.WithTOTPKey(bytes.Repeat([]byte{9}, 32)))
	admin, err := ids.Bootstrap(ctx, "root", accessPassword)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-60 * time.Second)
	secret, err := ids.EnrolTOTP(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ids.ConfirmTOTP(ctx, admin, totpAt(t, secret, past), past); err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return NewHandlerWithIdentity(svc, ids, ""), secret
}

func TestSignIn_SecondFactorIsRequiredAndChecked(t *testing.T) {
	h, secret := secondFactorServer(t)
	body := func(code string) string {
		return fmt.Sprintf(`{"login":"root","password":%q,"code":%q}`, accessPassword, code)
	}

	if rec := do(t, h, "POST", "/api/v1/admin/session", body(""), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("password only = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/admin/session", body("000000"), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong code = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/admin/session", body(totpAt(t, secret, time.Now())), ""); rec.Code >= 300 {
		t.Fatalf("right code = %d, want a session", rec.Code)
	}
}
