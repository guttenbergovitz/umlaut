package dynamostore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type creatingAPI struct {
	API
	calls chan struct{}
}

func (a *creatingAPI) DescribeTable(context.Context, *dynamodb.DescribeTableInput, ...func(*dynamodb.Options)) (*dynamodb.DescribeTableOutput, error) {
	select {
	case a.calls <- struct{}{}:
	default:
	}
	return &dynamodb.DescribeTableOutput{
		Table: &types.TableDescription{TableStatus: types.TableStatusCreating},
	}, nil
}

func TestWaitTable_ReturnsPromptlyOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	api := &creatingAPI{calls: make(chan struct{}, 1)}

	done := make(chan error, 1)
	go func() {
		done <- waitTable(ctx, api, "umlt_test_articles")
	}()

	<-api.calls
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waitTable error = %v, want context.Canceled", err)
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("waitTable did not return promptly after context cancellation")
	}
}
