package main

import (
	"context"
	"fmt"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/s3store"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
)

// openDynamoDB builds the DynamoDB content and identity stores for prefix. Credentials and region come
// from the AWS SDK default chain; AWS_ENDPOINT_URL_DYNAMODB points it at LocalStack in development.
func openDynamoDB(ctx context.Context, prefix string, model *schema.Model, ensure bool) (*dynamostore.Store, *dynamostore.IdentityStore, error) {
	cfg, err := awscfg.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("serve: aws settings: %w", err)
	}
	client := dynamodb.NewFromConfig(cfg)
	contentStore := dynamostore.New(client, prefix, model)
	idStore := dynamostore.NewIdentity(client, prefix+"_identity")
	if ensure {
		if err := contentStore.EnsureTables(ctx); err != nil {
			return nil, nil, fmt.Errorf("ensure dynamodb tables: %w", err)
		}
		if err := idStore.EnsureIdentityTable(ctx); err != nil {
			return nil, nil, fmt.Errorf("ensure dynamodb identity table: %w", err)
		}
	}
	return contentStore, idStore, nil
}

// newS3MediaStore returns an S3-backed original store for bucket and prefix.
func newS3MediaStore(ctx context.Context, bucket, prefix string) (media.Store, error) {
	cfg, err := awscfg.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("serve: aws settings: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) { o.UsePathStyle = true })
	return s3store.New(client, bucket, prefix), nil
}
