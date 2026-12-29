package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestStore_PassesTheContract(t *testing.T) {
	t.Parallel()
	contracttest.Run(t, func(t *testing.T) content.Repository {
		s, err := Open(filepath.Join(t.TempDir(), "umlaut.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func TestStore_DataSurvivesReopen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "umlaut.db")
	ctx := context.Background()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ins, err := s.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Kept"}})
	if err != nil {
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
	got, err := reopened.Get(ctx, "articles", ins.ID)
	if err != nil {
		t.Fatalf("Get after reopen error = %v; the record was lost", err)
	}
	if got.Data["title"] != "Kept" {
		t.Fatalf("after reopen, title = %v, want Kept", got.Data["title"])
	}
}
