package sqlitestore_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func TestSQLiteRepository_ScheduleIndexContract(t *testing.T) {
	t.Parallel()
	contracttest.RunScheduleIndex(t, func(t *testing.T) content.Repository {
		s, err := sqlitestore.Open(t.TempDir() + "/sched.db")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func TestSQLiteRepository_ScheduleOutcomeCASContract(t *testing.T) {
	t.Parallel()
	contracttest.RunScheduleOutcomeCAS(t, func(t *testing.T) content.Repository {
		s, err := sqlitestore.Open(t.TempDir() + "/cas.db")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}
