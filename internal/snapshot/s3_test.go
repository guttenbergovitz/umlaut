package snapshot

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// putRecorder keeps the last PutObject input. The embedded interface is never called.
type putRecorder struct {
	S3API
	in *s3.PutObjectInput
}

func (p *putRecorder) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	p.in = in
	return &s3.PutObjectOutput{}, nil
}

func TestS3Sink_PutSetsContentTypeAndCacheControl(t *testing.T) {
	for key, want := range map[string]string{
		"articles/1.json": "application/json",
		"articles/1.md":   "text/markdown; charset=utf-8",
		"llms.txt":        "text/plain; charset=utf-8",
	} {
		api := &putRecorder{}
		if err := (S3Sink{API: api, Bucket: "b"}).Put(context.Background(), key, nil); err != nil {
			t.Fatal(err)
		}
		if got := aws.ToString(api.in.ContentType); got != want {
			t.Errorf("%s: Content-Type = %q, want %q", key, got, want)
		}
		if got := aws.ToString(api.in.CacheControl); got != CacheControl {
			t.Errorf("%s: Cache-Control = %q, want %q", key, got, CacheControl)
		}
	}
}
