package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestSetPassword_AdminChangesAnotherAccount(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, err := svc.Bootstrap(ctx, "root", strong)
	if err != nil {
		t.Fatal(err)
	}
	ed, err := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := svc.IssueToken(ctx, ed)
	if err != nil {
		t.Fatal(err)
	}
	const fresh = "another long passphrase"
	if err := svc.SetPassword(ctx, admin, ed.ID, fresh); err != nil {
		t.Fatalf("SetPassword = %v", err)
	}
	if _, err := svc.SignIn(ctx, "ed", fresh); err != nil {
		t.Errorf("new password does not sign in: %v", err)
	}
	if _, err := svc.SignIn(ctx, "ed", strong); err == nil {
		t.Error("old password still signs in")
	}
	if _, err := svc.Authenticate(ctx, plain); err == nil {
		t.Error("token survived a password change")
	}
}

func TestSetPassword_RefusesWeakAndUnauthorised(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ed, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if err := svc.SetPassword(ctx, admin, ed.ID, "short"); !errors.Is(err, identity.ErrWeakPassword) {
		t.Errorf("weak = %v, want ErrWeakPassword", err)
	}
	if err := svc.SetPassword(ctx, ed, admin.ID, "another long passphrase"); !errors.Is(err, identity.ErrForbidden) {
		t.Errorf("by editor = %v, want ErrForbidden", err)
	}
}
