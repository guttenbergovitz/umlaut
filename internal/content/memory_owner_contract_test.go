package content_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestMemoryOwnerContract(t *testing.T) {
	contracttest.RunOwner(t, func(t *testing.T) content.Repository { return content.NewMemoryRepository() })
	contracttest.RunSingleton(t, func(t *testing.T) content.Repository { return content.NewMemoryRepository() })
	contracttest.RunDelete(t, func(t *testing.T) content.Repository { return content.NewMemoryRepository() })
}
