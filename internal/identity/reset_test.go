package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestResetPassword_ChangesThePasswordAndEndsOldAccess(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	tok, err := svc.IssueToken(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartSession(ctx, "root", strong, "")
	if err != nil {
		t.Fatal(err)
	}
	const next = "a brand new passphrase"
	if err := svc.ResetPassword(ctx, "root", next); err != nil {
		t.Fatalf("ResetPassword = %v", err)
	}
	if _, err := svc.SignIn(ctx, "root", next); err != nil {
		t.Fatalf("new password refused: %v", err)
	}
	if _, err := svc.SignIn(ctx, "root", strong); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("old password = %v, want ErrInvalidCredentials", err)
	}
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("old token = %v, want ErrUnauthenticated", err)
	}
	if _, err := svc.SessionUser(ctx, started.Token); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("old session = %v, want ErrUnauthenticated", err)
	}
	events, _ := svc.Audit(ctx, admin, 10)
	found := false
	for _, e := range events {
		if e.Action == "password.reset" && e.Target == "root" && e.Actor == "cli" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no password.reset event by cli in %+v", events)
	}
}

func TestResetPassword_RefusesWeakAndUnknown(t *testing.T) {
	ctx := context.Background()
	svc, _ := matrixSetup(t)
	if err := svc.ResetPassword(ctx, "root", "short"); !errors.Is(err, identity.ErrWeakPassword) {
		t.Fatalf("weak = %v, want ErrWeakPassword", err)
	}
	if err := svc.ResetPassword(ctx, "nobody", "a brand new passphrase"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unknown login = %v, want ErrNotFound", err)
	}
}
