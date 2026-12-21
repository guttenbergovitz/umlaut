package memory_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/contracttest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
)

func TestMemoryRepositoryContract(t *testing.T) {
	contracttest.Run(t, func(t *testing.T) identity.Repository { return memory.New() })
}
