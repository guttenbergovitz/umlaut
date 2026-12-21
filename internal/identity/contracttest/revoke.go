package contracttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunRevokeAll checks that one user's tokens and sessions can be ended without touching
// another user's (used by a password reset).
func RunRevokeAll(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()

	t.Run("RevokeAll_EndsOnlyThisUsersAccess", func(t *testing.T) {
		repo := newRepo(t)
		a, err := repo.CreateUser(ctx, identity.User{Login: "a", Role: "admin", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		b, err := repo.CreateUser(ctx, identity.User{Login: "b", Role: "admin", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		ta, _ := repo.CreateToken(ctx, identity.Token{UserID: a.ID, Hash: "ta"})
		tb, _ := repo.CreateToken(ctx, identity.Token{UserID: b.ID, Hash: "tb"})
		_ = repo.CreateSession(ctx, identity.Session{Hash: "sa", UserID: a.ID, CSRF: "c", ExpiresAt: now.Add(time.Hour)})
		_ = repo.CreateSession(ctx, identity.Session{Hash: "sb", UserID: b.ID, CSRF: "c", ExpiresAt: now.Add(time.Hour)})

		if err := repo.RevokeUserTokens(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if err := repo.DeleteUserSessions(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		gotA, _ := repo.TokenByHash(ctx, "ta")
		if gotA.RevokedAt == nil {
			t.Fatal("a's token is still live")
		}
		gotB, _ := repo.TokenByHash(ctx, "tb")
		if gotB.RevokedAt != nil || gotB.ID != tb.ID {
			t.Fatalf("b's token changed: %+v", gotB)
		}
		if _, err := repo.SessionByHash(ctx, "sa", now); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("a's session = %v, want ErrNotFound", err)
		}
		if _, err := repo.SessionByHash(ctx, "sb", now); err != nil {
			t.Fatalf("b's session lost: %v", err)
		}
		_ = ta
	})
}
