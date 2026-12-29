package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

const schemaCLIModelV1 = `collections:
  articles:
    label: title
    fields:
      title:
        type: text
        max_length: 100
      status:
        type: select
        options: [draft, live]
    access_patterns:
      - {name: by_title, sort: title}
`

var schemaCLIModelBreaking = strings.Replace(schemaCLIModelV1, "      status:\n        type: select\n        options: [draft, live]\n", "", 1)

func TestSchemaCLI_SqliteApplyAndReconcileAndGate(t *testing.T) {
	dir := t.TempDir()
	dbFile := filepath.Join(dir, "schema.db")
	m1 := writeModel(t, dir, "m1.yaml", schemaCLIModelV1)
	mb := writeModel(t, dir, "mb.yaml", schemaCLIModelBreaking)
	var out strings.Builder

	if err := runSchema([]string{"apply", "--schema", m1, "--db", dbFile}, func(string) string { return "" }, &out); err != nil {
		t.Fatalf("initial apply: %v", err)
	}
	if !strings.Contains(out.String(), "baseline saved") {
		t.Fatalf("apply output = %q", out.String())
	}

	// Breaking apply without --accept-breaking refuses and keeps baseline.
	out.Reset()
	err := runSchema([]string{"apply", "--schema", mb, "--db", dbFile}, func(string) string { return "" }, &out)
	if err == nil || !strings.Contains(err.Error(), "field articles.status removed") {
		t.Fatalf("breaking apply error = %v", err)
	}
	st, err := sqlitestore.Open(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	gotBase, ok, bErr := st.AppliedModel(t.Context())
	if bErr != nil || !ok || string(gotBase) != schemaCLIModelV1 {
		t.Fatalf("baseline changed on refused apply: ok=%v body=%q err=%v", ok, gotBase, bErr)
	}

	// Publish a record through a separate service so reconcile has public work to write.
	model, _ := schema.Load([]byte(schemaCLIModelV1))
	svc := content.NewService(model, st)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "From reconcile", "status": "live"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	snapDir := filepath.Join(dir, "snap")
	out.Reset()
	if err := runSchema([]string{"reconcile", "--schema", m1, "--db", dbFile, "--snapshot-dir", snapDir}, func(string) string { return "" }, &out); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if !strings.Contains(out.String(), "reconcile ok") {
		t.Fatalf("reconcile output = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(snapDir, "articles", rec.ID+".json")); err != nil {
		t.Fatalf("reconcile did not write public record snapshot: %v", err)
	}

	// With --accept-breaking the new baseline is saved.
	if err := runSchema([]string{"apply", "--schema", mb, "--db", dbFile, "--accept-breaking"}, func(string) string { return "" }, &out); err != nil {
		t.Fatalf("accepted breaking apply: %v", err)
	}
}

func TestSchemaCLI_DynamoDBApplyGateAndReconcileOnLocalStack(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_DYNAMODB_ENDPOINT is not set; start LocalStack (task dev:up) to run DynamoDB CLI tests")
	}
	t.Setenv("AWS_ENDPOINT_URL_DYNAMODB", endpoint)
	t.Setenv("AWS_DEFAULT_REGION", "us-east-1")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")

	var b [4]byte
	_, _ = rand.Read(b[:])
	prefix := "umlt_schemacli_" + hex.EncodeToString(b[:])
	model, err := schema.Load([]byte(schemaCLIModelV1))
	if err != nil {
		t.Fatal(err)
	}
	// Cleanup every table this prefix creates.
	t.Cleanup(func() {
		ctx := context.Background()
		cfg, _ := awsCfgForTest(ctx)
		cl := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = &endpoint })
		names := []string{prefix + "_identity", prefix + "_schedules"}
		for typ := range model.Collections {
			names = append(names, prefix+"_"+typ)
		}
		for _, n := range names {
			_, _ = cl.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: aws.String(n)})
		}
	})

	dir := t.TempDir()
	m1 := writeModel(t, dir, "m1.yaml", schemaCLIModelV1)
	mb := writeModel(t, dir, "mb.yaml", schemaCLIModelBreaking)
	noEnvCLI := func(string) string { return "" }

	// 1. schema apply on DynamoDB provisions tables without serving HTTP and saves baseline.
	var out strings.Builder
	if err = runSchema([]string{"apply", "--schema", m1, "--dynamodb-prefix", prefix}, noEnvCLI, &out); err != nil {
		t.Fatalf("DynamoDB schema apply: %v", err)
	}
	if !strings.Contains(out.String(), "baseline saved") || !strings.Contains(out.String(), "created tables:") {
		t.Fatalf("DynamoDB apply output = %q", out.String())
	}

	// 2. Startup gate on buildApp now enforces the baseline on DynamoDB.
	_, _, cleanup, err := buildServer([]string{"--schema", m1, "--dynamodb-prefix", prefix, "--snapshot-dir", filepath.Join(dir, "snap1")}, noEnv)
	if err != nil {
		t.Fatalf("buildApp after apply should pass gate: %v", err)
	}
	cleanup()

	// Breaking startup without flag refuses.
	_, _, _, brErr := buildServer([]string{"--schema", mb, "--dynamodb-prefix", prefix}, noEnvCLI)
	if brErr == nil || !strings.Contains(brErr.Error(), "field articles.status removed") {
		t.Fatalf("DynamoDB breaking startup error = %v, want field articles.status removed", brErr)
	}

	// schema apply with breaking also refuses without --accept-breaking and preserves stored baseline.
	if err = runSchema([]string{"apply", "--schema", mb, "--dynamodb-prefix", prefix}, noEnvCLI, &out); err == nil {
		t.Fatal("schema apply must refuse breaking change without --accept-breaking")
	}

	// Startup gate override via env UMLAUT_ACCEPT_SCHEMA_CHANGE=true works and saves new baseline.
	envAccept := func(k string) string {
		if k == "UMLAUT_ACCEPT_SCHEMA_CHANGE" {
			return "true"
		}
		return ""
	}
	_, _, cleanup2, err := buildServer([]string{"--schema", mb, "--dynamodb-prefix", prefix}, envAccept)
	if err != nil {
		t.Fatalf("buildApp with UMLAUT_ACCEPT_SCHEMA_CHANGE=true should pass: %v", err)
	}
	cleanup2()

	// Reconcile rebuilds public copy and claims from DynamoDB via CLI.
	// Publish one record directly on DynamoDB store.
	ctx := context.Background()
	cfg, _ := awsCfgForTest(ctx)
	cl := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = &endpoint })
	cStore := dynamostore.New(cl, prefix, model)
	svc := content.NewService(model, cStore)
	r, err := svc.Create(ctx, "articles", map[string]any{"title": "Published on DynamoDB"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "articles", r.ID); err != nil {
		t.Fatal(err)
	}
	snapDir := filepath.Join(dir, "snap-reconcile")
	out.Reset()
	if err := runSchema([]string{"reconcile", "--schema", mb, "--dynamodb-prefix", prefix, "--snapshot-dir", snapDir}, noEnvCLI, &out); err != nil {
		t.Fatalf("DynamoDB reconcile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(snapDir, "articles", r.ID+".json")); err != nil {
		t.Fatalf("DynamoDB reconcile did not write public snapshot JSON: %v", err)
	}
}

func awsCfgForTest(ctx context.Context) (aws.Config, error) {
	return awscfg.LoadDefaultConfig(ctx,
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
}
