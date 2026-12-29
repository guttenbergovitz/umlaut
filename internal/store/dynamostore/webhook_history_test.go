package dynamostore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/webhook"
	"github.com/guttenbergovitz/umlaut/internal/webhook/contracttest"
)

func TestDynamoWebhookHistory_RunHistoryContract(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_DYNAMODB_ENDPOINT is not set; start LocalStack (task dev:up) to run DynamoDB tests")
	}
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = &endpoint })
	contracttest.RunHistory(t, func(t *testing.T) webhook.HistoryStore {
		var b [4]byte
		_, _ = rand.Read(b[:])
		repo := NewIdentity(client, "umlt_wh_hist_"+hex.EncodeToString(b[:]))
		ctx := context.Background()
		if err := repo.EnsureIdentityTable(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = repo.DeleteIdentityTable(context.Background()) })
		return repo.WebhookHistory()
	})
}
