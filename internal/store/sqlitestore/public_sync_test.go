package sqlitestore_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func TestSQLiteRepository_PublicSyncContract(t *testing.T) {
	t.Parallel()
	contracttest.RunPublicSync(t, func(t *testing.T) content.Repository {
		s, err := sqlitestore.Open(t.TempDir() + "/test.db")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}
