package contracttest

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunListTokens checks that a user's tokens are listed without anyone else's.
func RunListTokens(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("ListUserTokens_OnlyThatUser", func(t *testing.T) {
		repo := newRepo(t)
		a, _ := repo.CreateUser(ctx, identity.User{Login: "la", Role: "admin", Status: identity.StatusActive})
		b, _ := repo.CreateUser(ctx, identity.User{Login: "lb", Role: "admin", Status: identity.StatusActive})
		_, _ = repo.CreateToken(ctx, identity.Token{UserID: a.ID, Hash: "x1"})
		_, _ = repo.CreateToken(ctx, identity.Token{UserID: a.ID, Hash: "x2"})
		_, _ = repo.CreateToken(ctx, identity.Token{UserID: b.ID, Hash: "y1"})
		got, err := repo.ListUserTokens(ctx, a.ID)
		if err != nil || len(got) != 2 {
			t.Fatalf("ListUserTokens(a) = %d tokens, %v; want 2", len(got), err)
		}
		for _, tok := range got {
			if tok.UserID != a.ID {
				t.Fatalf("another user's token listed: %+v", tok)
			}
		}
	})
}
