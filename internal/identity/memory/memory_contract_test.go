package memory_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/contracttest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
)

func TestMemoryRepositoryContract(t *testing.T) {
	newRepo := func(t *testing.T) identity.Repository { return memory.New() }
	contracttest.Run(t, newRepo)
	contracttest.RunRoles(t, newRepo)
	contracttest.RunFields(t, newRepo)
	contracttest.RunAudit(t, newRepo)
	contracttest.RunSessions(t, newRepo)
	contracttest.RunResetTokens(t, newRepo)
	contracttest.RunRevokeAll(t, newRepo)
	contracttest.RunListTokens(t, newRepo)
	contracttest.RunTOTP(t, newRepo)
}
