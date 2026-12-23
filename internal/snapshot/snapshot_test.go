package snapshot_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

// service returns a content service with the example model, an in-memory repository and sink as its publisher.
func service(t *testing.T, sink snapshot.Sink) *content.Service {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	svc.SetPublisher(snapshot.New(sink))
	return svc
}

// scenario drives the public copy through create, publish, edit, republish, unpublish and delete, and checks
// the objects a reader would see after each step.
func scenario(t *testing.T, sink snapshot.Sink, listAll func() []string, read func(key string) (string, bool)) {
	t.Helper()
	ctx := context.Background()
	svc := service(t, sink)

	a, err := svc.Create(ctx, "articles", map[string]any{"title": "Hi"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(ctx, "articles", map[string]any{"title": "Draft only"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "articles", a.ID); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, read, "articles/"+a.ID+".json"); !strings.Contains(got, `"title":"Hi"`) {
		t.Fatalf("published object = %s, want the live title", got)
	}
	if _, ok := read("articles/" + b.ID + ".json"); ok {
		t.Fatal("an unpublished record has a public object")
	}
	if got := mustRead(t, read, "articles/index.json"); !strings.Contains(got, `"count":1`) {
		t.Fatalf("index = %s, want count 1", got)
	}
	if got := mustRead(t, read, "manifest.json"); !strings.Contains(got, `"articles"`) {
		t.Fatalf("manifest = %s, want the articles type", got)
	}

	// A draft edit does not reach the public copy until the record is published again (ADR 0050).
	if _, err := svc.Update(ctx, "articles", a.ID, map[string]any{"title": "Changed"}); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, read, "articles/"+a.ID+".json"); !strings.Contains(got, `"title":"Hi"`) {
		t.Fatalf("draft edit reached the public copy: %s", got)
	}
	if _, err := svc.Publish(ctx, "articles", a.ID); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, read, "articles/"+a.ID+".json"); !strings.Contains(got, `"title":"Changed"`) {
		t.Fatalf("republish did not write the new live title: %s", got)
	}

	if _, err := svc.Unpublish(ctx, "articles", a.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := read("articles/" + a.ID + ".json"); ok {
		t.Fatal("unpublished record still has a public object")
	}
	if got := mustRead(t, read, "articles/index.json"); !strings.Contains(got, `"count":0`) {
		t.Fatalf("index after unpublish = %s, want count 0", got)
	}

	if _, err := svc.Publish(ctx, "articles", b.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "articles", b.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := read("articles/" + b.ID + ".json"); ok {
		t.Fatal("deleted record still has a public object")
	}
	for _, k := range listAll() {
		if strings.HasSuffix(k, ".json") && strings.Contains(k, "articles/") && !strings.HasSuffix(k, "index.json") {
			t.Fatalf("stray public object after all steps: %s", k)
		}
	}
}

func mustRead(t *testing.T, read func(string) (string, bool), key string) string {
	t.Helper()
	body, ok := read(key)
	if !ok {
		t.Fatalf("missing object %s", key)
	}
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("object %s is not JSON: %v", key, err)
	}
	return body
}

func TestSnapshot_DirSinkFollowsPublishAndDelete(t *testing.T) {
	dir := t.TempDir()
	sink := snapshot.DirSink{Dir: dir}
	read := func(key string) (string, bool) {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(key)))
		if errors.Is(err, os.ErrNotExist) {
			return "", false
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(b), true
	}
	list := func() []string {
		keys, err := sink.List(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(keys)
		return keys
	}
	scenario(t, sink, list, read)
}

// TestSnapshot_S3SinkFollowsPublishAndDelete runs the same scenario on S3 (LocalStack in development). It is
// skipped without UMLAUT_S3_ENDPOINT.
func TestSnapshot_S3SinkFollowsPublishAndDelete(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_S3_ENDPOINT is not set; start LocalStack (task dev:up) to run the S3 tests")
	}
	cfg, err := awscfg.LoadDefaultConfig(context.Background(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = &endpoint
		o.UsePathStyle = true
	})
	bucket := "umlt-snap-" + strings.ToLower(strings.ReplaceAll(t.Name(), "_", "-"))
	bucket = bucket[:min(len(bucket), 60)]
	ctx := context.Background()
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &bucket}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		list, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{Bucket: &bucket})
		if err == nil {
			for _, o := range list.Contents {
				_, _ = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: &bucket, Key: o.Key})
			}
		}
		_, _ = client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{Bucket: &bucket})
	})
	sink := snapshot.S3Sink{API: client, Bucket: bucket, Prefix: "public/"}
	read := func(key string) (string, bool) {
		out, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: strPtr("public/" + key)})
		if err != nil {
			return "", false
		}
		defer func() { _ = out.Body.Close() }()
		body, err := io.ReadAll(out.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body), true
	}
	list := func() []string {
		keys, err := sink.List(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(keys)
		return keys
	}
	scenario(t, sink, list, read)
}

func strPtr(s string) *string { return &s }
