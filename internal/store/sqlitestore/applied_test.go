package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAppliedModel_IsAbsentOnANewDatabase(t *testing.T) {
	t.Parallel()
	s, err := Open(filepath.Join(t.TempDir(), "umlaut.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	_, ok, err := s.AppliedModel(context.Background())
	if err != nil || ok {
		t.Fatalf("AppliedModel on a new database = ok %v, err %v; want absent", ok, err)
	}
}

func TestAppliedModel_IsRememberedAcrossReopenAndReplaced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "umlaut.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveAppliedModel(ctx, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveAppliedModel(ctx, []byte("second")); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	got, ok, err := reopened.AppliedModel(ctx)
	if err != nil || !ok || string(got) != "second" {
		t.Fatalf("AppliedModel after reopen = %q, ok %v, err %v; want the latest save", got, ok, err)
	}
}
