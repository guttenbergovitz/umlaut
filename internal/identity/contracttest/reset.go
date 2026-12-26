package contracttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunResetTokens checks the password reset part of the identity contract (ADR 0048).
func RunResetTokens(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	put := func(t *testing.T, repo identity.Repository, hash, user string, expires time.Time) {
		t.Helper()
		if err := repo.PutResetToken(ctx, identity.ResetToken{Hash: hash, UserID: user, ExpiresAt: expires}); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(t *testing.T, repo identity.Repository, hash string) {
		t.Helper()
		if _, err := repo.TakeResetToken(ctx, hash, now); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("token %s = %v, want ErrNotFound", hash, err)
		}
	}

	t.Run("ResetTokens_AreTakenOnce", func(t *testing.T) {
		repo := newRepo(t)
		put(t, repo, "a", "u1", now.Add(time.Hour))
		got, err := repo.TakeResetToken(ctx, "a", now)
		if err != nil || got.UserID != "u1" {
			t.Fatalf("take = %+v, %v", got, err)
		}
		gone(t, repo, "a")
	})

	t.Run("ResetTokens_ExpireAndAreReplacedAndDeleted", func(t *testing.T) {
		repo := newRepo(t)
		put(t, repo, "old", "u1", now.Add(-time.Second))
		gone(t, repo, "old")
		put(t, repo, "first", "u1", now.Add(time.Hour))
		put(t, repo, "other", "u2", now.Add(time.Hour))
		put(t, repo, "second", "u1", now.Add(time.Hour))
		gone(t, repo, "first")
		if err := repo.DeleteResetTokens(ctx, "u1"); err != nil {
			t.Fatal(err)
		}
		gone(t, repo, "second")
		if _, err := repo.TakeResetToken(ctx, "other", now); err != nil {
			t.Fatalf("another user's token = %v", err)
		}
		if err := repo.DeleteResetTokens(ctx, "nobody"); err != nil {
			t.Fatal(err)
		}
	})
}
