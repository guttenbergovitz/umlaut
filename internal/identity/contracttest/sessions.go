package contracttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunSessions checks the session part of the identity contract (ADR 0017 of the reference).
func RunSessions(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()

	t.Run("Sessions_FindUntilExpiredOrDeleted", func(t *testing.T) {
		repo := newRepo(t)
		if err := repo.CreateSession(ctx, identity.Session{Hash: "live", UserID: "u1", CSRF: "c1", ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		got, err := repo.SessionByHash(ctx, "live", now)
		if err != nil || got.UserID != "u1" || got.CSRF != "c1" {
			t.Fatalf("SessionByHash(live) = %+v, %v", got, err)
		}
		if err := repo.CreateSession(ctx, identity.Session{Hash: "old", UserID: "u1", CSRF: "c2", ExpiresAt: now.Add(-time.Second)}); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.SessionByHash(ctx, "old", now); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("expired session = %v, want ErrNotFound", err)
		}
		if err := repo.DeleteSession(ctx, "live"); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.SessionByHash(ctx, "live", now); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("deleted session = %v, want ErrNotFound", err)
		}
	})
}
