package content_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestMemoryRepository_PassesTheContract(t *testing.T) {
	contracttest.Run(t, func(t *testing.T) content.Repository {
		return content.NewMemoryRepository()
	})
}
