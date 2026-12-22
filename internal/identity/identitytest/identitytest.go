// Package identitytest builds identity services for tests. It uses the cheapest password work factor,
// so tests that create accounts do not pay for production hashing each time. It sits under internal/,
// and production code (cmd/umlaut serve and reset-password) must keep calling identity.NewService.
package identitytest

import (
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

// Service returns an identity service over repo with the minimal password work factor.
func Service(repo identity.Repository) *identity.Service {
	return identity.NewService(repo, identity.WithPasswordCost(password.Minimal()))
}
