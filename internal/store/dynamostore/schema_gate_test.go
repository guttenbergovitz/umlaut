package dynamostore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/content"
	contentschema "github.com/guttenbergovitz/umlaut/internal/schema"
)

func schemaTestClient(t *testing.T) *dynamodb.Client {
	t.Helper()
	endpoint := osGetenvDynamo()
	if endpoint == "" {
		t.Skip("UMLAUT_DYNAMODB_ENDPOINT is not set; start LocalStack (task dev:up) to run DynamoDB tests")
	}
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	return dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = &endpoint })
}

func osGetenvDynamo() string {
	return os.Getenv("UMLAUT_DYNAMODB_ENDPOINT")
}

func newHex4(t *testing.T) string {
	t.Helper()
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

func cleanupTables(t *testing.T, client *dynamodb.Client, prefix string, model *contentschema.Model) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		names := []string{prefix + "_identity", prefix + "_schedules"}
		for typ := range model.Collections {
			names = append(names, prefix+"_"+typ)
		}
		for _, name := range names {
			_, _ = client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: &name})
		}
	})
}

func TestDynamoStore_AppliedModelAndEnsureSchemaBackfillGSI(t *testing.T) {
	client := schemaTestClient(t)
	prefix := "umlt_schemagate_" + newHex4(t)
	ctx := context.Background()

	model1, err := contentschema.Load([]byte(`
collections:
  articles:
    fields:
      title: {type: text, required: true}
      status: {type: text}
    access_patterns:
      - {name: by_status, equal: [status]}
`))
	if err != nil {
		t.Fatal(err)
	}
	cleanupTables(t, client, prefix, model1)
	store1 := New(client, prefix, model1)

	// AppliedModel absent initially; identity table ensured via EnsureSchema.
	rep1, err := store1.EnsureSchema(ctx)
	if err != nil {
		t.Fatalf("EnsureSchema v1: %v", err)
	}
	if len(rep1.CreatedTables) == 0 {
		t.Fatalf("EnsureSchema v1 reported no created tables: %+v", rep1)
	}
	_, ok, appErr := store1.AppliedModel(ctx)
	if appErr != nil || ok {
		t.Fatalf("AppliedModel before save = (ok=%v, err=%v), want absent", ok, appErr)
	}
	baseYAML := []byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n")
	if err = store1.SaveAppliedModel(ctx, baseYAML); err != nil {
		t.Fatalf("SaveAppliedModel: %v", err)
	}
	gotBody, ok, err := store1.AppliedModel(ctx)
	if err != nil || !ok || string(gotBody) != string(baseYAML) {
		t.Fatalf("AppliedModel after save = (%q, %v, %v)", gotBody, ok, err)
	}
	// Idempotent second EnsureSchema: nothing new to create or add.
	repAgain, err := store1.EnsureSchema(ctx)
	if err != nil || len(repAgain.CreatedTables) != 0 || len(repAgain.AddedGSIs) != 0 {
		t.Fatalf("second EnsureSchema not idempotent: (%+v, %v)", repAgain, err)
	}

	// Write one published record so the new GSI has an item to backfill.
	svc := content.NewService(model1, store1)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Alpha", "status": "live"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}

	// Model v2 adds a new access pattern -> must be added to the existing table via UpdateTable and waited on.
	model2, err := contentschema.Load([]byte(`
collections:
  articles:
    fields:
      title: {type: text, required: true}
      status: {type: text}
    access_patterns:
      - {name: by_status, equal: [status]}
      - {name: by_status_title, equal: [status], sort: title}
`))
	if err != nil {
		t.Fatal(err)
	}
	store2 := New(client, prefix, model2)
	rep2, err := store2.EnsureSchema(ctx)
	if err != nil {
		t.Fatalf("EnsureSchema v2: %v", err)
	}
	if len(rep2.AddedGSIs) != 1 || !strings.Contains(rep2.AddedGSIs[0], "pat_by_status_title") {
		t.Fatalf("AddedGSIs = %+v, want one pat_by_status_title entry", rep2.AddedGSIs)
	}
	// Query through the newly added GSI.
	rows, err := store2.ListMatching(ctx, "articles", content.Match{Equal: map[string]any{"status": "live"}, SortField: "title", Limit: 10})
	if err != nil || len(rows) != 1 || rows[0].ID != rec.ID {
		t.Fatalf("ListMatching via backfilled GSI = (%d rows, err=%v), want 1 row for %s", len(rows), err, rec.ID)
	}
}
