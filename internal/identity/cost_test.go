package identity_test

import (
	"context"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

// Production hashes use the default work factor (ADR 0012).
func TestNewService_DefaultCostIsProduction(t *testing.T) {
	svc := identity.NewService(memory.New())
	u, err := svc.Bootstrap(context.Background(), "root", "a long enough passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.PasswordHash, "m=65536,t=3,p=2") {
		t.Fatalf("default hash = %q, want the production work factor", u.PasswordHash)
	}
}

// A cheaper cost is recorded in the hash and still signs in.
func TestWithPasswordCost_IsRecordedAndStillSignsIn(t *testing.T) {
	svc := identity.NewService(memory.New(), identity.WithPasswordCost(password.Minimal()))
	u, err := svc.Bootstrap(context.Background(), "root", "a long enough passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.PasswordHash, "m=8,t=1,p=1") {
		t.Fatalf("hash = %q, want the minimal work factor recorded", u.PasswordHash)
	}
	if _, err := svc.SignIn(context.Background(), "root", "a long enough passphrase"); err != nil {
		t.Fatalf("SignIn with cheap hash: %v", err)
	}
}
