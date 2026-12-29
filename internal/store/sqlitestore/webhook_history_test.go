package sqlitestore_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
	"github.com/guttenbergovitz/umlaut/internal/webhook/contracttest"
)

func TestSQLiteWebhookHistory_RunHistoryContract(t *testing.T) {
	t.Parallel()
	contracttest.RunHistory(t, func(t *testing.T) webhook.HistoryStore {
		s, err := sqlitestore.Open(t.TempDir() + "/wh.db")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s.WebhookHistory()
	})
}
