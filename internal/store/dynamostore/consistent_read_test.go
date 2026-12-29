package dynamostore

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/content"
	contentschema "github.com/guttenbergovitz/umlaut/internal/schema"
)

type getRecorder struct {
	API
	in *dynamodb.GetItemInput
}

func (g *getRecorder) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	g.in = in
	return &dynamodb.GetItemOutput{}, nil
}

// Snapshot deltas re-read a record right after its write commits; LocalStack never returns stale reads.
func TestStoreGet_UsesConsistentRead(t *testing.T) {
	api := &getRecorder{}
	model := &contentschema.Model{Collections: map[string]contentschema.Collection{"articles": {}}}
	if _, err := New(api, "t", model).Get(t.Context(), "articles", "a1"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
	if !aws.ToBool(api.in.ConsistentRead) {
		t.Fatal("Get reads with eventual consistency")
	}
}
