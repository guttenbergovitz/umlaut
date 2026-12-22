package contracttest

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// RunTOTP checks the second-factor storage contract (ADR 0048): steps are accepted once and only
// forward, the first accepted code confirms the factor, and recovery codes are single use.
func RunTOTP(t *testing.T, newRepo func(t *testing.T) identity.Repository) {
	t.Helper()
	ctx := context.Background()

	newUser := func(t *testing.T, repo identity.Repository, login string) identity.User {
		t.Helper()
		u, err := repo.CreateUser(ctx, identity.User{Login: login, Role: "admin", Status: identity.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}

	t.Run("GetTOTP_NotEnrolledIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		u := newUser(t, repo, "t1")
		if _, err := repo.GetTOTP(ctx, u.ID); !errors.Is(err, identity.ErrNotFound) {
			t.Fatalf("GetTOTP error = %v, want ErrNotFound", err)
		}
	})

	t.Run("PutTOTP_ThenGetReturnsIt", func(t *testing.T) {
		repo := newRepo(t)
		u := newUser(t, repo, "t2")
		if err := repo.PutTOTP(ctx, u.ID, identity.TOTPCredential{Sealed: "s1"}); err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetTOTP(ctx, u.ID)
		if err != nil || got.Sealed != "s1" || got.Confirmed {
			t.Fatalf("GetTOTP = %+v, %v; want pending s1", got, err)
		}
	})

	t.Run("RecordTOTPUse_OnlyForwardAndOnce", func(t *testing.T) {
		repo := newRepo(t)
		u := newUser(t, repo, "t3")
		_ = repo.PutTOTP(ctx, u.ID, identity.TOTPCredential{Sealed: "s"})
		for _, tc := range []struct {
			step int64
			want bool
		}{{5, true}, {5, false}, {4, false}, {6, true}} {
			ok, err := repo.RecordTOTPUse(ctx, u.ID, tc.step)
			if err != nil || ok != tc.want {
				t.Fatalf("RecordTOTPUse(%d) = %v, %v; want %v", tc.step, ok, err, tc.want)
			}
		}
		got, _ := repo.GetTOTP(ctx, u.ID)
		if !got.Confirmed || got.LastStep != 6 {
			t.Fatalf("after uses = %+v; want confirmed at step 6", got)
		}
	})

	t.Run("PutTOTP_RefusesAConfirmedFactor", func(t *testing.T) {
		repo := newRepo(t)
		u := newUser(t, repo, "t4")
		_ = repo.PutTOTP(ctx, u.ID, identity.TOTPCredential{Sealed: "s"})
		_, _ = repo.RecordTOTPUse(ctx, u.ID, 1)
		if err := repo.PutTOTP(ctx, u.ID, identity.TOTPCredential{Sealed: "other"}); !errors.Is(err, identity.ErrTOTPAlreadyOn) {
			t.Fatalf("PutTOTP on confirmed = %v, want ErrTOTPAlreadyOn", err)
		}
	})

	t.Run("RecoveryCodes_EachWorksOnceAndReplaceClearsOld", func(t *testing.T) {
		repo := newRepo(t)
		u := newUser(t, repo, "t5")
		if err := repo.ReplaceRecoveryCodes(ctx, u.ID, []string{"aa", "bb"}); err != nil {
			t.Fatal(err)
		}
		if ok, _ := repo.UseRecoveryCode(ctx, u.ID, "aa"); !ok {
			t.Fatal("first use of aa refused")
		}
		if ok, _ := repo.UseRecoveryCode(ctx, u.ID, "aa"); ok {
			t.Fatal("second use of aa accepted")
		}
		if err := repo.ReplaceRecoveryCodes(ctx, u.ID, []string{"cc"}); err != nil {
			t.Fatal(err)
		}
		if ok, _ := repo.UseRecoveryCode(ctx, u.ID, "bb"); ok {
			t.Fatal("old code bb accepted after replace")
		}
		if ok, _ := repo.UseRecoveryCode(ctx, u.ID, "cc"); !ok {
			t.Fatal("new code cc refused")
		}
	})
}
