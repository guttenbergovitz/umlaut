package contracttest

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// runLinks checks the e-mail lookup and external identity links of ADR 0047.
func runLinks(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("UserByEmail_FindsIgnoringCase_EmptyAndUnknownAreNotFound", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive, Email: "ann@example.test"}); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.CreateUser(ctx, identity.User{Login: "bob", Role: "editor", Status: identity.StatusActive}); err != nil {
			t.Fatal(err)
		}
		got, err := repo.UserByEmail(ctx, "ANN@example.test")
		if err != nil || got.Login != "ann" {
			t.Fatalf("UserByEmail = %+v, %v; want ann", got, err)
		}
		if _, err := repo.UserByEmail(ctx, ""); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("empty e-mail error = %v, want ErrNotFound", err)
		}
		if _, err := repo.UserByEmail(ctx, "nobody@example.test"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("unknown e-mail error = %v, want ErrNotFound", err)
		}
	})

	t.Run("LinkIdentity_ResolvesTheUserAndRefusesAnotherOwner", func(t *testing.T) {
		repo := newRepo(t)
		ann, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		bob, err := repo.CreateUser(ctx, identity.User{Login: "bob", Role: "editor", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: "https://idp.test", Subject: "s-1", UserID: ann.ID}); lerr != nil {
			t.Fatalf("LinkIdentity error = %v", lerr)
		}
		// Linking again to the same user is harmless.
		if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: "https://idp.test", Subject: "s-1", UserID: ann.ID}); lerr != nil {
			t.Fatalf("relink to same user error = %v", lerr)
		}
		got, err := repo.UserByIdentity(ctx, "https://idp.test", "s-1")
		if err != nil || got.ID != ann.ID {
			t.Fatalf("UserByIdentity = %+v, %v; want ann", got, err)
		}
		if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: "https://idp.test", Subject: "s-1", UserID: bob.ID}); !errors.Is(lerr, identity.ErrIdentityLinked) {
			t.Fatalf("link to another user error = %v, want ErrIdentityLinked", lerr)
		}
		still, _ := repo.UserByIdentity(ctx, "https://idp.test", "s-1")
		if still.ID != ann.ID {
			t.Fatalf("refused link moved the identity to %s", still.Login)
		}
	})

	t.Run("UserByIdentity_SameSubjectOtherIssuerIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		ann, err := repo.CreateUser(ctx, identity.User{Login: "ann", Role: "editor", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		if lerr := repo.LinkIdentity(ctx, identity.Link{Issuer: "https://idp.test", Subject: "s-1", UserID: ann.ID}); lerr != nil {
			t.Fatal(lerr)
		}
		if _, err := repo.UserByIdentity(ctx, "https://other.test", "s-1"); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("other issuer error = %v, want ErrNotFound", err)
		}
	})
}
