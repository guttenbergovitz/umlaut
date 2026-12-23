package dynamostore

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/content/contracttest"
)

// TestDynamoContract runs the shared content repository contract suites against DynamoDB (LocalStack in
// development). Each subtest gets a fresh set of tables. Without UMLAUT_DYNAMODB_ENDPOINT it is skipped.
func TestDynamoContract(t *testing.T) {
	newRepo := func(t *testing.T) content.Repository {
		t.Helper()
		store, _ := newTestStore(t)
		return store
	}
	contracttest.Run(t, newRepo)
	contracttest.RunSingleton(t, newRepo)
	contracttest.RunDelete(t, newRepo)
}
