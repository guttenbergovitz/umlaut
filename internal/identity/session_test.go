package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestSession_StartUseAndEnd(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	ed, err := svc.CreateUser(ctx, admin, "ed-s", strong, "editor")
	if err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartSession(ctx, "ed-s", strong, "")
	if err != nil || started.Token == "" || started.CSRF == "" || started.Token == started.CSRF {
		t.Fatalf("StartSession = %+v, %v", started, err)
	}
	u, err := svc.SessionUser(ctx, started.Token)
	if err != nil || u.ID != ed.ID {
		t.Fatalf("SessionUser = %+v, %v; want the editor", u, err)
	}
	if err := svc.VerifyCSRF(ctx, started.Token, started.CSRF); err != nil {
		t.Fatalf("right CSRF = %v", err)
	}
	if err := svc.VerifyCSRF(ctx, started.Token, "wrong"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("wrong CSRF = %v, want ErrForbidden", err)
	}
	if err := svc.EndSession(ctx, started.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SessionUser(ctx, started.Token); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("ended session = %v, want ErrUnauthenticated", err)
	}
}

func TestSession_DisabledAccountLosesItsSession(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	ed, _ := svc.CreateUser(ctx, admin, "ed-d", strong, "editor")
	started, err := svc.StartSession(ctx, "ed-d", strong, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetStatus(ctx, admin, ed.ID, identity.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SessionUser(ctx, started.Token); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("disabled account session = %v, want ErrUnauthenticated", err)
	}
}

func TestSession_BadCredentialsGiveNoSession(t *testing.T) {
	svc, _ := matrixSetup(t)
	if _, err := svc.StartSession(context.Background(), "root", "wrong password here", ""); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("bad password = %v, want ErrInvalidCredentials", err)
	}
}
