// Package s3store keeps media originals in an S3 bucket. Its Store has the same methods as media.DiskStore,
// so an installation can keep originals on S3 instead of a directory.
package s3store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// API is the part of the S3 client the store uses. The AWS client satisfies it.
type API interface {
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	DeleteObject(ctx context.Context, in *s3.DeleteObjectInput, opts ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// Store keeps originals as objects under one prefix of a bucket.
type Store struct {
	api    API
	bucket string
	prefix string
}

// New returns a store on bucket, with keys under prefix (which may be empty).
func New(api API, bucket, prefix string) Store {
	return Store{api: api, bucket: bucket, prefix: prefix}
}

// checkName refuses names that are not one safe path segment, as media does for disk files.
func checkName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return errors.New("media: file name is not a safe path segment")
	}
	return nil
}

func (s Store) key(name string) string { return s.prefix + name }

// Put writes a file. An S3 object write is atomic, so no temporary object is needed.
func (s Store) Put(name string, data []byte) error {
	if err := checkName(name); err != nil {
		return err
	}
	_, err := s.api.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: &s.bucket,
		Key:    aws(s.key(name)),
		Body:   bytes.NewReader(data),
	})
	if err != nil {
		return fmt.Errorf("put original %s: %w", name, err)
	}
	return nil
}

// Get reads a file by name. A missing file matches os.ErrNotExist, as with media.DiskStore.
func (s Store) Get(name string) ([]byte, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	out, err := s.api.GetObject(context.Background(), &s3.GetObjectInput{Bucket: &s.bucket, Key: aws(s.key(name))})
	var missing *types.NoSuchKey
	if errors.As(err, &missing) {
		return nil, fmt.Errorf("get original %s: %w", name, os.ErrNotExist)
	}
	if err != nil {
		return nil, fmt.Errorf("get original %s: %w", name, err)
	}
	defer func() { _ = out.Body.Close() }()
	data, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, fmt.Errorf("read original %s: %w", name, err)
	}
	return data, nil
}

// Delete removes a file. A file that is not there is not an error, as with media.DiskStore.
func (s Store) Delete(name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if _, err := s.api.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: &s.bucket, Key: aws(s.key(name))}); err != nil {
		return fmt.Errorf("delete original %s: %w", name, err)
	}
	return nil
}

func aws(s string) *string { return &s }
