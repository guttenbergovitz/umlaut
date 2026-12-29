package webhook_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/webhook"
	"github.com/guttenbergovitz/umlaut/internal/webhook/contracttest"
)

func TestMemoryHistory_RunHistoryContract(t *testing.T) {
	contracttest.RunHistory(t, func(*testing.T) webhook.HistoryStore { return webhook.NewMemoryHistory() })
}
