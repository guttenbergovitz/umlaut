package sqlitestore

import (
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	identitycontract "github.com/guttenbergovitz/umlaut/internal/identity/contracttest"
)

// TestIdentityContract runs the shared identity contract against SQLite (ADR 0012).
func TestIdentityContract(t *testing.T) {
	t.Parallel()
	newRepo := func(t *testing.T) identity.Repository {
		s, err := Open(filepath.Join(t.TempDir(), "identity.db"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s.Identity()
	}
	identitycontract.Run(t, newRepo)
	identitycontract.RunRoles(t, newRepo)
	identitycontract.RunFields(t, newRepo)
	identitycontract.RunAudit(t, newRepo)
	identitycontract.RunSessions(t, newRepo)
	identitycontract.RunResetTokens(t, newRepo)
	identitycontract.RunRevokeAll(t, newRepo)
	identitycontract.RunListTokens(t, newRepo)
	identitycontract.RunTOTP(t, newRepo)
}
