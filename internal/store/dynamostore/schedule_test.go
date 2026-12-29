package dynamostore

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

func TestDynamoRepository_ScheduleIndexContract(t *testing.T) {
	contracttest.RunScheduleIndex(t, func(t *testing.T) content.Repository {
		store, _ := newTestStore(t)
		return store
	})
}

func TestDynamoRepository_ScheduleOutcomeCASContract(t *testing.T) {
	contracttest.RunScheduleOutcomeCAS(t, func(t *testing.T) content.Repository {
		store, _ := newTestStore(t)
		return store
	})
}
