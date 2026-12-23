package main

import (
	"context"
	"errors"
	"fmt"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

// newSnapshotSink returns where the public copy goes, or nil when neither flag is set. The S3 client reads
// its credentials and region from the environment; AWS_ENDPOINT_URL_S3 points it at LocalStack in development.
func newSnapshotSink(ctx context.Context, dir, bucket string) (snapshot.Sink, error) {
	switch {
	case dir != "" && bucket != "":
		return nil, errors.New("serve: use one of --snapshot-dir and --snapshot-s3, not both")
	case dir != "":
		return snapshot.DirSink{Dir: dir}, nil
	case bucket != "":
		cfg, err := awscfg.LoadDefaultConfig(ctx)
		if err != nil {
			return nil, fmt.Errorf("serve: aws settings: %w", err)
		}
		client := s3.NewFromConfig(cfg, func(o *s3.Options) { o.UsePathStyle = true })
		return snapshot.S3Sink{API: client, Bucket: bucket}, nil
	}
	return nil, nil
}
