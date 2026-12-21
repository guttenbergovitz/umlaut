package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
)

const strong = "a sufficiently long passphrase"

func newService(t *testing.T) (*identity.Service, *memory.Repo) {
	t.Helper()
	repo := memory.New()
	return identity.NewService(repo), repo
}

func TestBootstrapCreatesTheFirstAdminOnce(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, err := svc.Bootstrap(ctx, "root", strong)
	if err != nil || admin.Role != "admin" || admin.Status != identity.StatusActive {
		t.Fatalf("Bootstrap = %+v, %v; want an active admin", admin, err)
	}
	if _, err := svc.Bootstrap(ctx, "second", strong); !errors.Is(err, identity.ErrAlreadyBootstrapped) {
		t.Fatalf("second Bootstrap = %v, want ErrAlreadyBootstrapped", err)
	}
}

func TestSignInGivesTheSameErrorForWrongPasswordUnknownLoginAndDisabledUser(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	if u, err := svc.SignIn(ctx, "ROOT", strong); err != nil || u.ID != admin.ID {
		t.Fatalf("SignIn right = %+v, %v", u, err)
	}
	for name, try := range map[string]func() error{
		"wrong password": func() error { _, err := svc.SignIn(ctx, "root", "wrong wrong wrong"); return err },
		"unknown login":  func() error { _, err := svc.SignIn(ctx, "nobody", strong); return err },
	} {
		if err := try(); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatalf("%s: error = %v, want ErrInvalidCredentials", name, err)
		}
	}
}

func TestDisabledUserCannotSignIn(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	other, _ := svc.CreateUser(ctx, admin, "ann", strong, "editor")
	if err := svc.SetStatus(ctx, admin, other.ID, identity.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SignIn(ctx, "ann", strong); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("disabled SignIn = %v, want ErrInvalidCredentials", err)
	}
}

func TestTokenIsShownOnceAndStoredAsDigest(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	plain, err := svc.IssueToken(ctx, admin)
	if err != nil || len(plain) < 40 {
		t.Fatalf("IssueToken = %q, %v; want a long secret", plain, err)
	}
	if _, err = repo.TokenByHash(ctx, plain); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("the plain token is stored as-is: %v", err)
	}
	u, err := svc.Authenticate(ctx, plain)
	if err != nil || u.ID != admin.ID {
		t.Fatalf("Authenticate = %+v, %v", u, err)
	}
}

func TestRevokedTokenStopsWorking(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	plain, _ := svc.IssueToken(ctx, admin)
	if err := svc.RevokeOwnToken(ctx, plain); err != nil {
		t.Fatalf("RevokeOwnToken = %v", err)
	}
	if _, err := svc.Authenticate(ctx, plain); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("revoked token error = %v, want ErrUnauthenticated", err)
	}
}

func TestDisablingAUserStopsTheirTokens(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	ann, _ := svc.CreateUser(ctx, admin, "ann", strong, "editor")
	plain, _ := svc.IssueToken(ctx, ann)
	if err := svc.SetStatus(ctx, admin, ann.ID, identity.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, plain); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("token of a disabled user = %v, want ErrUnauthenticated", err)
	}
}

func TestLastActiveAdminCannotBeDisabledOrDemoted(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	if err := svc.SetStatus(ctx, admin, admin.ID, identity.StatusDisabled); !errors.Is(err, identity.ErrLastAdmin) {
		t.Fatalf("disable last admin = %v, want ErrLastAdmin", err)
	}
	if err := svc.SetRole(ctx, admin, admin.ID, "editor"); !errors.Is(err, identity.ErrLastAdmin) {
		t.Fatalf("demote last admin = %v, want ErrLastAdmin", err)
	}
	second, _ := svc.CreateUser(ctx, admin, "ann", strong, "admin")
	if err := svc.SetRole(ctx, admin, admin.ID, "editor"); err != nil {
		t.Fatalf("demote with a second admin = %v, want nil", err)
	}
	if err := svc.SetStatus(ctx, second, second.ID, identity.StatusDisabled); !errors.Is(err, identity.ErrLastAdmin) {
		t.Fatalf("disable the now-last admin = %v, want ErrLastAdmin", err)
	}
}

func TestPermissionsFollowTheRole(t *testing.T) {
	cases := map[string][]identity.Permission{
		"viewer": {identity.PermContentRead},
		"editor": {identity.PermContentRead, identity.PermContentReadDrafts, identity.PermContentWrite, identity.PermContentPublish},
		"admin": {identity.PermContentRead, identity.PermContentReadDrafts, identity.PermContentWrite,
			identity.PermContentPublish, identity.PermUsersManage},
	}
	for role, allowed := range cases {
		u := identity.User{Role: role, Status: identity.StatusActive}
		for _, p := range allowed {
			if !identity.Can(u, p) {
				t.Errorf("%s should have %s", role, p)
			}
		}
	}
	if identity.Can(identity.User{Role: "editor", Status: identity.StatusActive}, identity.PermUsersManage) {
		t.Error("editor must not manage users")
	}
	if identity.Can(identity.User{Role: "viewer", Status: identity.StatusDisabled}, identity.PermContentRead) {
		t.Error("a disabled user has no permissions")
	}
}

func TestOnlyAdminsCreateUsers(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	editor, _ := svc.CreateUser(ctx, admin, "ed", strong, "editor")
	if _, err := svc.CreateUser(ctx, editor, "new", strong, "viewer"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor CreateUser = %v, want ErrForbidden", err)
	}
}

func TestCreateUserRejectsUnknownRoleAndWeakPassword(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)
	admin, _ := svc.Bootstrap(ctx, "root", strong)
	if _, err := svc.CreateUser(ctx, admin, "x", strong, "superuser"); !errors.Is(err, identity.ErrUnknownRole) {
		t.Fatalf("unknown role = %v, want ErrUnknownRole", err)
	}
	if _, err := svc.CreateUser(ctx, admin, "y", "short", "viewer"); !errors.Is(err, identity.ErrWeakPassword) {
		t.Fatalf("short password = %v, want ErrWeakPassword", err)
	}
}
