// Package contracttest holds the tests every forms.Store must pass.
package contracttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/forms"
)

// Run checks the store contract against stores returned by newStore.
func Run(t *testing.T, newStore func(t *testing.T) forms.Store) {
	t.Helper()
	ctx := context.Background()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(t *testing.T, s forms.Store, form, name string, at time.Time) forms.Submission {
		t.Helper()
		got, err := s.Add(ctx, forms.Submission{Form: form, CreatedAt: at, Data: map[string]any{"name": name}})
		if err != nil || got.ID == "" {
			t.Fatalf("Add = %+v, %v", got, err)
		}
		return got
	}
	names := func(t *testing.T, s forms.Store, form string) []string {
		t.Helper()
		list, err := s.List(ctx, form)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, sub := range list {
			if sub.Form != form {
				t.Fatalf("form = %q", sub.Form)
			}
			name, _ := sub.Data["name"].(string)
			out = append(out, name)
		}
		return out
	}
	want := func(t *testing.T, got []string, names ...string) {
		t.Helper()
		if len(got) != len(names) {
			t.Fatalf("got %v, want %v", got, names)
		}
		for i := range names {
			if got[i] != names[i] {
				t.Fatalf("got %v, want %v", got, names)
			}
		}
	}

	t.Run("List_IsOneFormNewestFirst", func(t *testing.T) {
		s := newStore(t)
		add(t, s, "contact", "first", start)
		add(t, s, "other", "elsewhere", start)
		add(t, s, "contact", "second", start.Add(time.Minute))
		want(t, names(t, s, "contact"), "second", "first")
		list, err := s.List(ctx, "contact")
		if err != nil || !list[1].CreatedAt.Equal(start) {
			t.Fatalf("time = %v, %v", list, err)
		}
	})

	t.Run("Purge_RemovesOnlyOlderOnesOfThatForm", func(t *testing.T) {
		s := newStore(t)
		add(t, s, "contact", "old", start)
		add(t, s, "contact", "kept", start.Add(time.Hour))
		add(t, s, "other", "elsewhere", start)
		if err := s.Purge(ctx, "contact", start.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		want(t, names(t, s, "contact"), "kept")
		want(t, names(t, s, "other"), "elsewhere")
	})

	t.Run("SetReadAndDelete_NeedTheFormAndTheID", func(t *testing.T) {
		s := newStore(t)
		sub := add(t, s, "contact", "one", start)
		if err := s.SetRead(ctx, "contact", sub.ID, true); err != nil {
			t.Fatal(err)
		}
		if list, _ := s.List(ctx, "contact"); len(list) != 1 || !list[0].Read {
			t.Fatalf("read = %v", list)
		}
		for _, err := range []error{
			s.SetRead(ctx, "other", sub.ID, false), s.SetRead(ctx, "contact", "missing", true), s.Delete(ctx, "other", sub.ID),
		} {
			if !errors.Is(err, forms.ErrNotFound) {
				t.Errorf("error = %v, want ErrNotFound", err)
			}
		}
		if err := s.Delete(ctx, "contact", sub.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, "contact", sub.ID); !errors.Is(err, forms.ErrNotFound) {
			t.Errorf("second delete = %v", err)
		}
		want(t, names(t, s, "contact"))
		want(t, names(t, s, "other"))
	})
}
