package content_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestMemoryRepository_PublicSyncContract(t *testing.T) {
	contracttest.RunPublicSync(t, func(*testing.T) content.Repository { return content.NewMemoryRepository() })
}
