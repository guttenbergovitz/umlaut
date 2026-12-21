package contracttest

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunAudit checks the audit part of the identity contract (ADR 0072 of the reference).
func RunAudit(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("Audit_NewestFirstAndLimited", func(t *testing.T) {
		repo := newRepo(t)
		for _, a := range []string{"one", "two", "three"} {
			if err := repo.AppendAudit(ctx, identity.AuditEvent{Actor: "root", Action: a, Target: "t"}); err != nil {
				t.Fatal(err)
			}
		}
		got, err := repo.ListAudit(ctx, 2)
		if err != nil || len(got) != 2 || got[0].Action != "three" || got[1].Action != "two" {
			t.Fatalf("ListAudit(2) = %+v, %v; want three then two", got, err)
		}
		if got[0].At.IsZero() {
			t.Fatal("event has no time")
		}
	})
}
