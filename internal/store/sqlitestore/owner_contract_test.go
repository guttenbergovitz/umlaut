package sqlitestore

import (
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestOwnerContract(t *testing.T) {
	t.Parallel()
	contracttest.RunSingleton(t, newContentRepo)
	contracttest.RunDelete(t, newContentRepo)
	contracttest.RunOwner(t, func(t *testing.T) content.Repository {
		s, err := Open(filepath.Join(t.TempDir(), "owner.db"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func newContentRepo(t *testing.T) content.Repository {
	s, err := Open(filepath.Join(t.TempDir(), "singleton.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
