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

	"github.com/guttenbergovitz/umlaut/internal/forms"
	formscontract "github.com/guttenbergovitz/umlaut/internal/forms/contracttest"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/contracttest"
)

// TestDynamoIdentityContract runs the same identity contract suites as the memory and SQLite repositories,
// against DynamoDB (LocalStack in development). Without UMLAUT_DYNAMODB_ENDPOINT it is skipped.
func TestDynamoIdentityContract(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_DYNAMODB_ENDPOINT is not set")
	}
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = &endpoint })
	newRepo := func(t *testing.T) identity.Repository {
		t.Helper()
		var b [4]byte
		_, _ = rand.Read(b[:])
		repo := NewIdentity(client, "umlt_test_identity_"+hex.EncodeToString(b[:]))
		ctx := context.Background()
		if err := repo.EnsureIdentityTable(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = repo.DeleteIdentityTable(context.Background()) })
		return repo
	}
	formscontract.Run(t, func(t *testing.T) forms.Store {
		store, ok := newRepo(t).(*IdentityStore)
		if !ok {
			t.Fatal("not the DynamoDB store")
		}
		return store.Forms()
	})
	contracttest.Run(t, newRepo)
	contracttest.RunRoles(t, newRepo)
	contracttest.RunFields(t, newRepo)
	contracttest.RunAudit(t, newRepo)
	contracttest.RunSessions(t, newRepo)
	contracttest.RunResetTokens(t, newRepo)
	contracttest.RunRevokeAll(t, newRepo)
	contracttest.RunListTokens(t, newRepo)
	contracttest.RunTOTP(t, newRepo)
}
