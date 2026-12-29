package sqlitestore_test

import (
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/forms"
	"github.com/guttenbergovitz/umlaut/internal/forms/contracttest"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func TestForms_Contract(t *testing.T) {
	t.Parallel()
	contracttest.Run(t, func(t *testing.T) forms.Store {
		store, err := sqlitestore.Open(filepath.Join(t.TempDir(), "f.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		return store.Forms()
	})
}
