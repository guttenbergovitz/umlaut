package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestReset_GivesOneSingleUseLinkAndEndsOldAccess(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if grants, err := svc.RequestReset(ctx, "root"); err != nil || len(grants) != 0 {
		t.Fatalf("an account without an address got %v, %v", grants, err)
	}
	if err := svc.SetEmail(ctx, admin, admin.ID, "root@example.org"); err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartSession(ctx, "root", strong, "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.RequestReset(ctx, "ROOT@example.org")
	if err != nil || len(first) != 1 {
		t.Fatalf("by address = %v, %v", first, err)
	}
	second, err := svc.RequestReset(ctx, "root")
	if err != nil || len(second) != 1 {
		t.Fatalf("by login = %v, %v", second, err)
	}
	const next = "a brand new passphrase"
	if err = svc.CompleteReset(ctx, first[0].Token, next); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("replaced link = %v", err)
	}
	if err = svc.CompleteReset(ctx, second[0].Token, "short"); !errors.Is(err, identity.ErrWeakPassword) {
		t.Fatalf("weak = %v", err)
	}
	if err = svc.CompleteReset(ctx, second[0].Token, next); err != nil {
		t.Fatalf("a weak try must not spend the link: %v", err)
	}
	if err = svc.CompleteReset(ctx, second[0].Token, next); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("second use = %v", err)
	}
	if _, err = svc.SignIn(ctx, "root", next); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SessionUser(ctx, started.Token); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("old session = %v", err)
	}
}

func TestReset_RefusesDisabledAccountsAndLinksSentBeforeAChange(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	ann, err := svc.CreateUser(ctx, admin, "ann", strong, "editor")
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.SetEmail(ctx, admin, ann.ID, "ann@example.org"); err != nil {
		t.Fatal(err)
	}
	request := func() string {
		t.Helper()
		grants, grantErr := svc.RequestReset(ctx, "ann")
		if grantErr != nil || len(grants) != 1 {
			t.Fatalf("request = %v, %v", grants, grantErr)
		}
		return grants[0].Token
	}
	const next = "a brand new passphrase"
	for name, change := range map[string]func() error{
		"address":  func() error { return svc.SetEmail(ctx, admin, ann.ID, "new@example.org") },
		"password": func() error { return svc.SetPassword(ctx, admin, ann.ID, next) },
		"disabled": func() error { return svc.SetStatus(ctx, admin, ann.ID, identity.StatusDisabled) },
	} {
		if err = svc.SetStatus(ctx, admin, ann.ID, identity.StatusActive); err != nil {
			t.Fatal(err)
		}
		token := request()
		if err = change(); err != nil {
			t.Fatal(err)
		}
		if err = svc.CompleteReset(ctx, token, next); !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("link after %s change = %v", name, err)
		}
	}
	if err = svc.SetStatus(ctx, admin, ann.ID, identity.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if grants, err := svc.RequestReset(ctx, "ann"); err != nil || len(grants) != 0 {
		t.Errorf("disabled account got %v, %v", grants, err)
	}
}
