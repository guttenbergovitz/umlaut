// Package contracttest holds the tests every identity.Repository must pass (ADR 0005, ADR 0012).
package contracttest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// Run checks the repository contract against repositories returned by newRepo.
func Run(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	runLinks(t, newRepo)

	t.Run("CreateUser_AssignsAnIDAndReturnsTheUser", func(t *testing.T) {
		repo := newRepo(t)
		u, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive, PasswordHash: "h"})
		if err != nil {
			t.Fatalf("CreateUser error = %v", err)
		}
		if u.ID == "" || u.Login != "ann" || u.Role != "editor" {
			t.Fatalf("CreateUser returned %+v", u)
		}
	})

	t.Run("CreateUser_LoginIsUniqueIgnoringCase", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.CreateUser(ctx, identity.User{Login: "Ann", Role: "editor", Status: identity.StatusActive}); err != nil {
			t.Fatal(err)
		}
		_, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "viewer", Status: identity.StatusActive})
		if !errors.Is(err, identity.ErrLoginTaken) {
			t.Fatalf("second login error = %v, want ErrLoginTaken", err)
		}
	})

	t.Run("GetUserByLogin_FindsIgnoringCase_UnknownIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		created, err := repo.CreateUser(ctx, identity.User{Login: "Bob", Role: "viewer", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetUserByLogin(ctx, "BOB")
		if err != nil || got.ID != created.ID {
			t.Fatalf("GetUserByLogin = %+v, %v; want %s", got, err, created.ID)
		}
		if _, err := repo.GetUserByLogin(ctx, "nobody"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("unknown login error = %v, want ErrNotFound", err)
		}
	})

	t.Run("UpdateUser_PersistsStatusAndRole", func(t *testing.T) {
		repo := newRepo(t)
		u, err := repo.CreateUser(ctx, identity.User{Login: "cy", Role: "editor", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		u.Status = identity.StatusDisabled
		u.Role = "viewer"
		if err = repo.UpdateUser(ctx, u); err != nil {
			t.Fatalf("UpdateUser error = %v", err)
		}
		got, err := repo.GetUser(ctx, u.ID)
		if err != nil || got.Status != identity.StatusDisabled || got.Role != "viewer" {
			t.Fatalf("after update = %+v, %v", got, err)
		}
	})

	t.Run("UpdateUser_UnknownIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		err := repo.UpdateUser(ctx, identity.User{ID: "missing", Login: "x"})
		if !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("UpdateUser unknown = %v, want ErrNotFound", err)
		}
	})

	t.Run("ListUsers_ReturnsEveryUser", func(t *testing.T) {
		repo := newRepo(t)
		for _, l := range []string{"d1", "d2", "d3"} {
			if _, err := repo.CreateUser(ctx, identity.User{Login: l, Role: "viewer", Status: identity.StatusActive}); err != nil {
				t.Fatal(err)
			}
		}
		users, err := repo.ListUsers(ctx)
		if err != nil || len(users) != 3 {
			t.Fatalf("ListUsers = %d users, %v; want 3", len(users), err)
		}
	})

	t.Run("CreateToken_LookupByHash", func(t *testing.T) {
		repo := newRepo(t)
		u, err := repo.CreateUser(ctx, identity.User{Login: "eve", Role: "editor", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		tok, err := repo.CreateToken(ctx, identity.Token{UserID: u.ID, Hash: "sha256-of-secret"})
		if err != nil {
			t.Fatalf("CreateToken error = %v", err)
		}
		got, err := repo.TokenByHash(ctx, "sha256-of-secret")
		if err != nil || got.ID != tok.ID || got.UserID != u.ID {
			t.Fatalf("TokenByHash = %+v, %v", got, err)
		}
		if _, err := repo.TokenByHash(ctx, "other"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("unknown hash error = %v, want ErrNotFound", err)
		}
	})

	t.Run("RevokeToken_KeepsTheRowWithRevokedAt", func(t *testing.T) {
		repo := newRepo(t)
		u, _ := repo.CreateUser(ctx, identity.User{Login: "fay", Role: "editor", Status: identity.StatusActive})
		tok, err := repo.CreateToken(ctx, identity.Token{UserID: u.ID, Hash: "h1"})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.RevokeToken(ctx, tok.ID); err != nil {
			t.Fatalf("RevokeToken error = %v", err)
		}
		got, err := repo.TokenByHash(ctx, "h1")
		if err != nil || got.RevokedAt == nil {
			t.Fatalf("revoked token = %+v, %v; want RevokedAt set", got, err)
		}
		if err = repo.RevokeToken(ctx, "missing"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("revoke unknown = %v, want ErrNotFound", err)
		}
	})

	t.Run("ReturnedValues_DoNotAliasStoredData", func(t *testing.T) {
		repo := newRepo(t)
		u, _ := repo.CreateUser(ctx, identity.User{Login: "gil", Role: "editor", Status: identity.StatusActive})
		tok, _ := repo.CreateToken(ctx, identity.Token{UserID: u.ID, Hash: "h2"})
		_ = repo.RevokeToken(ctx, tok.ID)
		got, _ := repo.TokenByHash(ctx, "h2")
		*got.RevokedAt = got.RevokedAt.AddDate(100, 0, 0)
		again, _ := repo.TokenByHash(ctx, "h2")
		if again.RevokedAt.Equal(*got.RevokedAt) {
			t.Fatal("mutating a returned token changed the stored one")
		}
	})

	t.Run("ConcurrentCreates_AllSucceedWithDistinctLogins", func(t *testing.T) {
		repo := newRepo(t)
		var wg sync.WaitGroup
		errs := make(chan error, 20)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, err := repo.CreateUser(ctx, identity.User{Login: fmt.Sprintf("user%02d", i), Role: "viewer", Status: identity.StatusActive})
				errs <- err
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("concurrent CreateUser error = %v", err)
			}
		}
		users, _ := repo.ListUsers(ctx)
		if len(users) != 20 {
			t.Fatalf("after concurrent creates = %d users, want 20", len(users))
		}
	})
}
