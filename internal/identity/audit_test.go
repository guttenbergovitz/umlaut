package identity_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestAudit_MutationsAreRecordedWithoutSecrets(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	if _, err := svc.CreateRole(ctx, admin, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(ctx, admin, "bo", strong, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetGrant(ctx, admin, "reviewer", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	events, err := svc.Audit(ctx, admin, 50)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{"role.create": false, "user.create": false, "grant.set": false}
	for _, e := range events {
		if _, ok := seen[e.Action]; ok {
			seen[e.Action] = true
			if e.Actor != "root" {
				t.Fatalf("%s actor = %q, want root", e.Action, e.Actor)
			}
		}
		if strings.Contains(e.Detail, strong) || strings.Contains(e.Target, strong) {
			t.Fatalf("a password reached the audit log: %+v", e)
		}
	}
	for action, ok := range seen {
		if !ok {
			t.Fatalf("no %s event in %+v", action, events)
		}
	}
}

func TestAudit_OnlyUsersWithUsersManageReadIt(t *testing.T) {
	ctx := context.Background()
	svc, admin := matrixSetup(t)
	ed, _ := svc.CreateUser(ctx, admin, "ed-a", strong, "editor")
	if _, err := svc.Audit(ctx, ed, 10); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("editor reads audit = %v, want ErrForbidden", err)
	}
}
