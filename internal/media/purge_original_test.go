package media_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Purging a deleted record removes its original file too, not only the cached derivatives
// (umlaut-4vp). The file is found by the record's ID and any stored extension.
func TestPurge_RemovesTheOriginalFile(t *testing.T) {
	e := newEnv(t, nil)
	rec, err := e.svc.Upload(context.Background(), "u1", "Logo", "logo.png", pngBytes(t, 2, 2))
	if err != nil {
		t.Fatal(err)
	}
	orig := filepath.Join(e.dir, "originals", rec.ID+".png")
	if _, err := os.Stat(orig); err != nil {
		t.Fatalf("original not stored before purge: %v", err)
	}
	if err := e.content.Delete(context.Background(), "media", rec.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Purge(rec.ID); err != nil {
		t.Fatalf("Purge = %v", err)
	}
	if _, err := os.Stat(orig); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("original after purge: stat err = %v, want not exist", err)
	}
}
