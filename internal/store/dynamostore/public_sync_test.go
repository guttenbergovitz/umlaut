package dynamostore

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestDynamoRepository_PublicSyncContract(t *testing.T) {
	contracttest.RunPublicSync(t, func(t *testing.T) content.Repository {
		store, _ := newTestStore(t)
		return store
	})
}
