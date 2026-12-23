package s3store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/s3store"
)

// The S3 store must be usable wherever media keeps originals.
var _ media.Store = s3store.Store{}

// newStore makes a fresh bucket on the S3 endpoint in UMLAUT_S3_ENDPOINT (LocalStack in development) and
// removes it afterwards. Without the variable the test is skipped.
func newStore(t *testing.T) s3store.Store {
	t.Helper()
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
	var b [6]byte
	_, _ = rand.Read(b[:])
	bucket := "umlt-test-" + hex.EncodeToString(b[:])
	ctx := context.Background()
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &bucket}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		list, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &bucket})
		if err == nil {
			for _, o := range list.Contents {
				_, _ = client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &bucket, Key: o.Key})
			}
		}
		_, _ = client.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: &bucket})
	})
	return s3store.New(client, bucket, "originals/")
}

func TestStore_PutThenGetReturnsTheBytes(t *testing.T) {
	s := newStore(t)
	if err := s.Put("a.jpg", []byte("pixels")); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("a.jpg")
	if err != nil || string(got) != "pixels" {
		t.Fatalf("Get = %q, %v; want the bytes written", got, err)
	}
}

func TestStore_PutReplacesTheFile(t *testing.T) {
	s := newStore(t)
	_ = s.Put("a.jpg", []byte("old"))
	_ = s.Put("a.jpg", []byte("new"))
	if got, _ := s.Get("a.jpg"); string(got) != "new" {
		t.Fatalf("Get after overwrite = %q, want new", got)
	}
}

func TestStore_MissingFileIsNotExist(t *testing.T) {
	s := newStore(t)
	if _, err := s.Get("nope.jpg"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Get missing error = %v, want os.ErrNotExist", err)
	}
}

func TestStore_DeleteRemovesAndMissingIsNoError(t *testing.T) {
	s := newStore(t)
	_ = s.Put("a.jpg", []byte("x"))
	if err := s.Delete("a.jpg"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("a.jpg"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file survived delete: %v", err)
	}
	if err := s.Delete("a.jpg"); err != nil {
		t.Fatalf("delete of a missing file = %v, want nil", err)
	}
}

func TestStore_RefusesNamesThatAreNotOneSegment(t *testing.T) {
	s := newStore(t)
	for _, name := range []string{"", ".", "..", "a/b.jpg", `a\b.jpg`} {
		if err := s.Put(name, []byte("x")); err == nil {
			t.Errorf("Put(%q) accepted an unsafe name", name)
		}
		if _, err := s.Get(name); err == nil {
			t.Errorf("Get(%q) accepted an unsafe name", name)
		}
	}
}
