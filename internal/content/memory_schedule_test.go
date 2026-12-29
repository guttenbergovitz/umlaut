package content_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestMemoryRepository_ScheduleIndexContract(t *testing.T) {
	contracttest.RunScheduleIndex(t, func(*testing.T) content.Repository { return content.NewMemoryRepository() })
}

func TestMemoryRepository_ScheduleOutcomeCASContract(t *testing.T) {
	contracttest.RunScheduleOutcomeCAS(t, func(*testing.T) content.Repository { return content.NewMemoryRepository() })
}
