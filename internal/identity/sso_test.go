package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

const idp = "https://idp.test"

func ssoFixture(t *testing.T) (*identity.Service, *memory.Repo, identity.User) {
	t.Helper()
	repo := memory.New()
	svc := identity.NewService(repo, identity.WithPasswordCost(password.Minimal()))
	admin, err := svc.Bootstrap(context.Background(), "root", "a-long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	return svc, repo, admin
}

func TestSignInSSO_LinkedIdentitySignsInAndAuditsRole(t *testing.T) {
	ctx := context.Background()
	svc, repo, admin := ssoFixture(t)
	ann, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive, Email: "ann@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: idp, Subject: "s-1", UserID: ann.ID}); lerr != nil {
		t.Fatal(lerr)
	}
	started, err := svc.SignInSSO(ctx, identity.SSOPolicy{}, idp, "s-1", "", false)
	if err != nil {
		t.Fatalf("SignInSSO error = %v", err)
	}
	if started.User.ID != ann.ID || started.Token == "" {
		t.Fatalf("session for %+v", started.User)
	}
	evs, _ := svc.Audit(ctx, admin, 10)
	if !hasAudit(evs, "sso.session.start", "role=editor") {
		t.Fatalf("no audited role on sso.session.start: %+v", evs)
	}
}

func TestSignInSSO_UnmappedSubjectIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := ssoFixture(t)
	if _, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive, Email: "ann@example.test"}); err != nil {
		t.Fatal(err)
	}
	// Unverified address, unknown subject: refused, and the account is not linked.
	if _, err := svc.SignInSSO(ctx, identity.SSOPolicy{}, idp, "s-9", "ann@example.test", false); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("unverified error = %v, want ErrNotLinked", err)
	}
	// Verified address links, which is the only way a new subject reaches an account.
	if _, err := svc.SignInSSO(ctx, identity.SSOPolicy{}, idp, "s-9", "ann@example.test", true); err != nil {
		t.Fatalf("verified link error = %v", err)
	}
	// The same subject under another issuer is unmapped.
	if _, err := svc.SignInSSO(ctx, identity.SSOPolicy{}, "https://other.test", "s-9", "", false); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("other issuer error = %v, want ErrNotLinked", err)
	}
}

func TestSignInSSO_LinkedSubjectSignsInAsItsOwnerNotByEmail(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := ssoFixture(t)
	if _, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive, Email: "ann@example.test"}); err != nil {
		t.Fatal(err)
	}
	bob, err := repo.CreateUser(ctx, identity.User{Login: "bob", Role: "editor", Status: identity.StatusActive})
	if err != nil {
		t.Fatal(err)
	}
	if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: idp, Subject: "s-1", UserID: bob.ID}); lerr != nil {
		t.Fatal(lerr)
	}
	// The subject is bob's. A verified address that belongs to ann must not move it or sign in as ann.
	got, err := svc.SignInSSO(ctx, identity.SSOPolicy{}, idp, "s-1", "ann@example.test", true)
	if err != nil {
		t.Fatalf("SignInSSO error = %v", err)
	}
	if got.User.ID != bob.ID {
		t.Fatalf("signed in as %q, want bob", got.User.Login)
	}
	owner, err := repo.UserByIdentity(ctx, idp, "s-1")
	if err != nil || owner.ID != bob.ID {
		t.Fatalf("link moved to %+v, %v", owner, err)
	}
}

func TestSignInSSO_NoAutoProvisionRefusesUnknownAddress(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := ssoFixture(t)
	if _, err := svc.SignInSSO(ctx, identity.SSOPolicy{AutoProvision: false}, idp, "s-2", "new@example.test", true); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("error = %v, want ErrNotLinked", err)
	}
	if _, err := repo.GetUserByLogin(ctx, "new@example.test"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("account was created without auto-provision: %v", err)
	}
}

func TestSignInSSO_AutoProvisionCreatesDefaultRoleNeverAdmin(t *testing.T) {
	ctx := context.Background()
	svc, repo, admin := ssoFixture(t)
	started, err := svc.SignInSSO(ctx, identity.SSOPolicy{AutoProvision: true, DefaultRole: "viewer"}, idp, "s-3", "New@Example.test", true)
	if err != nil {
		t.Fatalf("provision error = %v", err)
	}
	if started.User.Role != "viewer" || started.User.Email != "new@example.test" {
		t.Fatalf("provisioned %+v", started.User)
	}
	if _, err := repo.UserByIdentity(ctx, idp, "s-3"); err != nil {
		t.Fatalf("identity not linked: %v", err)
	}
	evs, _ := svc.Audit(ctx, admin, 20)
	if !hasAudit(evs, "sso.provisioned", "role=viewer") {
		t.Fatalf("no audit of provisioning: %+v", evs)
	}
	if _, err := svc.SignInSSO(ctx, identity.SSOPolicy{AutoProvision: true, DefaultRole: "admin"}, idp, "s-4", "root2@example.test", true); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("admin default role error = %v, want ErrNotLinked", err)
	}
}

func TestSignInSSO_DisabledAccountIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := ssoFixture(t)
	ann, _ := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusDisabled, Email: "ann@example.test"})
	if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: idp, Subject: "s-1", UserID: ann.ID}); lerr != nil {
		t.Fatal(lerr)
	}
	if _, err := svc.SignInSSO(ctx, identity.SSOPolicy{}, idp, "s-1", "", false); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("disabled account error = %v, want ErrNotLinked", err)
	}
}

func TestSetEmail_NormalisesValidatesAndNeedsUsersManage(t *testing.T) {
	ctx := context.Background()
	svc, repo, admin := ssoFixture(t)
	ann, _ := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "viewer", Status: identity.StatusActive})
	if err := svc.SetEmail(ctx, admin, ann.ID, "  Ann@Example.TEST "); err != nil {
		t.Fatalf("SetEmail error = %v", err)
	}
	got, _ := repo.GetUser(ctx, ann.ID)
	if got.Email != "ann@example.test" {
		t.Fatalf("stored email %q", got.Email)
	}
	if err := svc.SetEmail(ctx, admin, ann.ID, "not-an-address"); !errors.Is(err, identity.ErrInvalidEmail) {
		t.Fatalf("invalid address error = %v", err)
	}
	viewer, _ := repo.CreateUser(ctx, identity.User{Login: "vee", Role: "viewer", Status: identity.StatusActive})
	if err := svc.SetEmail(ctx, viewer, ann.ID, "x@example.test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer SetEmail error = %v, want ErrForbidden", err)
	}
}

func hasAudit(evs []identity.AuditEvent, action, detail string) bool {
	for _, ev := range evs {
		if ev.Action == action && ev.Detail == detail {
			return true
		}
	}
	return false
}
