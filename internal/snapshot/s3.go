package snapshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

const versionMetadataKey = "snapshot-version"

// S3API is the part of the S3 client the sink uses. The AWS client satisfies it.
type S3API interface {
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(ctx context.Context, in *s3.DeleteObjectInput, opts ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	ListObjectsV2(ctx context.Context, in *s3.ListObjectsV2Input, opts ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

// CacheControl is set on every object. Keys are overwritten on publish, so the lifetime bounds how long
// CloudFront and browsers may serve the previous copy, including a record that was unpublished.
const CacheControl = "public, max-age=60"

// contentType follows the key's extension; the sink writes JSON records, Markdown records and llms.txt.
func contentType(key string) string {
	switch path.Ext(key) {
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	}
	return "application/json"
}

// S3Sink keeps the public copy as objects in a bucket. Keys are used as given, under Prefix.
type S3Sink struct {
	API    S3API
	Bucket string
	Prefix string
}

// Put writes an object. Readers see the old or the new object, never a partial one.
func (s S3Sink) Put(ctx context.Context, key string, body []byte) error {
	if err := checkKey(key); err != nil {
		return err
	}
	_, err := s.API.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(s.Bucket),
		Key:          aws.String(s.Prefix + key),
		Body:         bytes.NewReader(body),
		ContentType:  aws.String(contentType(key)),
		CacheControl: aws.String(CacheControl),
	})
	if err != nil {
		return fmt.Errorf("put %s: %w", key, err)
	}
	return nil
}

// Delete removes an object. A missing object is not an error on S3.
func (s S3Sink) Delete(ctx context.Context, key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if _, err := s.API.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.Bucket), Key: aws.String(s.Prefix + key)}); err != nil {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

// List returns the keys that start with prefix, following every page.
func (s S3Sink) List(ctx context.Context, prefix string) ([]string, error) {
	var keys []string
	in := &s3.ListObjectsV2Input{Bucket: aws.String(s.Bucket), Prefix: aws.String(s.Prefix + prefix)}
	for {
		page, err := s.API.ListObjectsV2(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", prefix, err)
		}
		for _, o := range page.Contents {
			keys = append(keys, (*o.Key)[len(s.Prefix):])
		}
		if !aws.ToBool(page.IsTruncated) {
			return keys, nil
		}
		in.ContinuationToken = page.NextContinuationToken
	}
}

func s3ErrorCode(err error) string {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		return apiErr.ErrorCode()
	}
	return ""
}

func isS3Conflict(err error) bool {
	switch s3ErrorCode(err) {
	case "PreconditionFailed", "ConditionalRequestConflict":
		return true
	}
	return false
}

func isS3NotFound(err error) bool {
	switch s3ErrorCode(err) {
	case "NoSuchKey", "NotFound", "NoSuchBucket":
		return true
	}
	return false
}

// GetVersioned reads an object together with its ETag and snapshot-version metadata (ADR 0070).
func (s S3Sink) GetVersioned(ctx context.Context, key string) ([]byte, string, int64, error) {
	if err := checkKey(key); err != nil {
		return nil, "", 0, err
	}
	out, err := s.API.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.Bucket), Key: aws.String(s.Prefix + key)})
	if err != nil {
		if isS3NotFound(err) {
			return nil, "", 0, ErrObjectNotFound
		}
		return nil, "", 0, fmt.Errorf("get %s: %w", key, err)
	}
	defer func() { _ = out.Body.Close() }()
	body, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, "", 0, fmt.Errorf("read %s: %w", key, err)
	}
	var version int64
	if raw := out.Metadata[versionMetadataKey]; raw != "" {
		version, _ = strconv.ParseInt(raw, 10, 64)
	}
	return body, aws.ToString(out.ETag), version, nil
}

// PutVersioned writes an object only if its current ETag matches etag (or it does not exist when etag is "").
func (s S3Sink) PutVersioned(ctx context.Context, key string, body []byte, etag string, version int64) (bool, error) {
	if err := checkKey(key); err != nil {
		return false, err
	}
	in := &s3.PutObjectInput{
		Bucket:       aws.String(s.Bucket),
		Key:          aws.String(s.Prefix + key),
		Body:         bytes.NewReader(body),
		ContentType:  aws.String(contentType(key)),
		CacheControl: aws.String(CacheControl),
		Metadata:     map[string]string{versionMetadataKey: strconv.FormatInt(version, 10)},
	}
	if etag == "" {
		in.IfNoneMatch = aws.String("*")
	} else {
		in.IfMatch = aws.String(etag)
	}
	if _, err := s.API.PutObject(ctx, in); err != nil {
		if isS3Conflict(err) {
			return false, nil
		}
		return false, fmt.Errorf("put versioned %s: %w", key, err)
	}
	return true, nil
}

// DeleteVersioned removes an object. Callers check the object version with GetVersioned first:
// S3 rejects If-Match on DeleteObject for non-versioned buckets with 501 NotImplemented.
func (s S3Sink) DeleteVersioned(ctx context.Context, key string, etag string) (bool, error) {
	if err := checkKey(key); err != nil {
		return false, err
	}
	_ = etag
	in := &s3.DeleteObjectInput{Bucket: aws.String(s.Bucket), Key: aws.String(s.Prefix + key)}
	if _, err := s.API.DeleteObject(ctx, in); err != nil {
		if isS3Conflict(err) || isS3NotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("delete versioned %s: %w", key, err)
	}
	return true, nil
}
