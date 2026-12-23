package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

// TestSite_FromPublishToS3 publishes records through the content service to S3, downloads the public
// objects the way a static build would, and builds the site from them. It needs LocalStack: without
// UMLAUT_S3_ENDPOINT it is skipped (task dev:test-static-site).
func TestSite_FromPublishToS3(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_S3_ENDPOINT is not set; start LocalStack (task dev:up) to run this test")
	}
	ctx := context.Background()
	cfg, err := awscfg.LoadDefaultConfig(ctx,
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = &endpoint
		o.UsePathStyle = true
	})
	bucket := "umlt-site-e2e-" + strconv.FormatInt(time.Now().UnixNano(), 36)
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

	// Publish through the content service, as the server does.
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	svc.SetPublisher(snapshot.New(snapshot.S3Sink{API: client, Bucket: bucket, Prefix: "public/"}))
	pub, err := svc.Create(ctx, "articles", map[string]any{"title": "<i>Live</i> & well"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "articles", pub.ID); err != nil {
		t.Fatal(err)
	}
	draft, err := svc.Create(ctx, "articles", map[string]any{"title": "Never shown"})
	if err != nil {
		t.Fatal(err)
	}

	// Download the public objects, as a static build would.
	snap := t.TempDir()
	list, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &bucket, Prefix: strPtr("public/")})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range list.Contents {
		rel := strings.TrimPrefix(*o.Key, "public/")
		out, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: o.Key})
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(out.Body)
		_ = out.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(snap, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	site := t.TempDir()
	if err := Build(snap, site); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(site, "articles", pub.ID+".html")); err != nil {
		t.Fatalf("published record has no page: %v", err)
	}
	if _, err := os.Stat(filepath.Join(site, "articles", draft.ID+".html")); !os.IsNotExist(err) {
		t.Fatalf("draft record has a page: %v", err)
	}
	page := read(t, filepath.Join(site, "articles", pub.ID+".html"))
	if !strings.Contains(page, "&lt;i&gt;Live&lt;/i&gt; &amp; well") {
		t.Errorf("live title missing or not escaped:\n%s", page)
	}
}

func strPtr(s string) *string { return &s }
