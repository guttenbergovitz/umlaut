package identity_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 test helper
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

var totpKey = bytes.Repeat([]byte{7}, 32)

func totpService(t *testing.T, key []byte) (*identity.Service, *memory.Repo, identity.User) {
	t.Helper()
	repo := memory.New()
	opts := []identity.Option{identity.WithPasswordCost(password.Minimal())}
	if key != nil {
		opts = append(opts, identity.WithTOTPKey(key))
	}
	svc := identity.NewService(repo, opts...)
	u, err := repo.CreateUser(context.Background(), identity.User{Login: "ada", Role: "admin", Status: identity.StatusActive})
	if err != nil {
		t.Fatal(err)
	}
	return svc, repo, u
}

// codeFor is an independent RFC 6238 code for a base32 secret at a time, used to check the service.
func codeFor(t *testing.T, secretB32 string, at time.Time) string {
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
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

func TestTOTP_EnrolConfirmVerifyAndReuse(t *testing.T) {
	ctx := context.Background()
	svc, _, u := totpService(t, totpKey)
	now := time.Unix(1_700_000_000, 0)

	secret, err := svc.EnrolTOTP(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := svc.ConfirmTOTP(ctx, u, codeFor(t, secret, now), now)
	if err != nil || len(codes) != 10 {
		t.Fatalf("ConfirmTOTP = %d codes, %v; want 10", len(codes), err)
	}
	if err := svc.VerifyTOTP(ctx, u, codeFor(t, secret, now), now); !errors.Is(err, identity.ErrInvalidCode) {
		t.Fatalf("same step after confirm = %v, want ErrInvalidCode (reused)", err)
	}

	next := now.Add(30 * time.Second)
	if err := svc.VerifyTOTP(ctx, u, codeFor(t, secret, next), next); err != nil {
		t.Fatalf("next step verify = %v", err)
	}
	if err := svc.VerifyTOTP(ctx, u, codeFor(t, secret, next), next); !errors.Is(err, identity.ErrInvalidCode) {
		t.Fatalf("replayed code = %v, want ErrInvalidCode", err)
	}

	stale := now.Add(120 * time.Second)
	if err := svc.VerifyTOTP(ctx, u, codeFor(t, secret, now), stale); !errors.Is(err, identity.ErrInvalidCode) {
		t.Fatalf("code outside the window = %v, want ErrInvalidCode", err)
	}
}

func TestTOTP_WrongCodeLeavesEnrolmentPending(t *testing.T) {
	ctx := context.Background()
	svc, _, u := totpService(t, totpKey)
	now := time.Unix(1_700_000_000, 0)
	if _, err := svc.EnrolTOTP(ctx, u); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmTOTP(ctx, u, "000000", now); !errors.Is(err, identity.ErrInvalidCode) {
		t.Fatalf("wrong confirm = %v, want ErrInvalidCode", err)
	}
	if err := svc.VerifyTOTP(ctx, u, "000000", now); !errors.Is(err, identity.ErrTOTPNotEnrolled) {
		t.Fatalf("verify while pending = %v, want ErrTOTPNotEnrolled", err)
	}
}

func TestTOTP_RecoveryCodesAreSingleUse(t *testing.T) {
	ctx := context.Background()
	svc, _, u := totpService(t, totpKey)
	now := time.Unix(1_700_000_000, 0)
	secret, _ := svc.EnrolTOTP(ctx, u)
	codes, err := svc.ConfirmTOTP(ctx, u, codeFor(t, secret, now), now)
	if err != nil {
		t.Fatal(err)
	}
	spelled := strings.ToUpper(strings.ReplaceAll(codes[0], "-", " "))
	if err := svc.UseRecoveryCode(ctx, u, spelled); err != nil {
		t.Fatalf("first use (spelled loosely) = %v", err)
	}
	if err := svc.UseRecoveryCode(ctx, u, codes[0]); !errors.Is(err, identity.ErrInvalidCode) {
		t.Fatalf("second use = %v, want ErrInvalidCode", err)
	}
	if err := svc.UseRecoveryCode(ctx, u, "not-a-code"); !errors.Is(err, identity.ErrInvalidCode) {
		t.Fatalf("unknown code = %v, want ErrInvalidCode", err)
	}
}

func TestTOTP_SecretIsSealedAtRest(t *testing.T) {
	ctx := context.Background()
	svc, repo, u := totpService(t, totpKey)
	secret, _ := svc.EnrolTOTP(ctx, u)
	cred, err := repo.GetTOTP(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cred.Sealed, secret) {
		t.Fatal("stored credential contains the plain secret")
	}
}

func TestTOTP_NeedsAValidKey(t *testing.T) {
	ctx := context.Background()
	svc, _, u := totpService(t, nil)
	if _, err := svc.EnrolTOTP(ctx, u); !errors.Is(err, identity.ErrNoSecondFactorKey) {
		t.Fatalf("no key = %v, want ErrNoSecondFactorKey", err)
	}
	short, _, u2 := totpService(t, []byte("too short"))
	if _, err := short.EnrolTOTP(ctx, u2); !errors.Is(err, identity.ErrTOTPKeyLength) {
		t.Fatalf("short key = %v, want ErrTOTPKeyLength", err)
	}
}

func TestTOTP_EventsAreAudited(t *testing.T) {
	ctx := context.Background()
	svc, repo, u := totpService(t, totpKey)
	now := time.Unix(1_700_000_000, 0)
	secret, _ := svc.EnrolTOTP(ctx, u)
	codes, _ := svc.ConfirmTOTP(ctx, u, codeFor(t, secret, now), now)
	_ = svc.VerifyTOTP(ctx, u, codeFor(t, secret, now), now)
	_ = svc.UseRecoveryCode(ctx, u, codes[0])

	events, err := repo.ListAudit(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, ev := range events {
		seen[ev.Action] = true
	}
	for _, want := range []string{"totp.enrol_started", "totp.enabled", "totp.reused", "totp.recovery_used"} {
		if !seen[want] {
			t.Fatalf("no audit event %q; got %v", want, seen)
		}
	}
}
