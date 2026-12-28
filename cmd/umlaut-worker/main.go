// Command umlaut-worker is the non-HTTP Lambda entry point packaged next to the server binary and
// run without the Lambda Web Adapter layer (ADR 0074). It handles SQS webhook batches today and is
// extended with EventBridge tasks by ADR 0073.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func main() {
	lambda.Start(dispatch)
}

// dispatch routes one raw Lambda event: SQS batches go to the webhook consumer. Later waves add
// non-SQS task envelopes here.
func dispatch(ctx context.Context, raw json.RawMessage) (any, error) {
	var envelope struct {
		Records []struct {
			EventSource string `json:"eventSource"`
		} `json:"Records"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && len(envelope.Records) > 0 && envelope.Records[0].EventSource == "aws:sqs" {
		cons, err := sqsConsumer(ctx)
		if err != nil {
			return nil, err
		}
		var sqsEv events.SQSEvent
		if err := json.Unmarshal(raw, &sqsEv); err != nil {
			return nil, fmt.Errorf("decode SQS event: %w", err)
		}
		return webhook.HandleSQSEvent(ctx, sqsEv, cons), nil
	}
	return nil, errors.New("unsupported worker event")
}

var (
	sqsOnce        sync.Once
	sqsConsumerVal *webhook.Consumer
	sqsInitErr     error
)

func sqsConsumer(ctx context.Context) (*webhook.Consumer, error) {
	sqsOnce.Do(func() {
		sqsConsumerVal, sqsInitErr = buildSQSConsumer(ctx)
	})
	return sqsConsumerVal, sqsInitErr
}

func buildSQSConsumer(ctx context.Context) (*webhook.Consumer, error) {
	prefix := os.Getenv("UMLAUT_DYNAMODB_PREFIX")
	if prefix == "" {
		return nil, errors.New("worker: UMLAUT_DYNAMODB_PREFIX is required")
	}
	whPath := os.Getenv("UMLAUT_WEBHOOKS_PATH")
	if whPath == "" {
		whPath = "webhooks.yaml"
	}
	data, err := os.ReadFile(whPath)
	if err != nil {
		return nil, fmt.Errorf("worker: read webhooks file: %w", err)
	}
	set, err := webhook.Load(data, os.Getenv)
	if err != nil {
		return nil, err
	}
	cfg, err := awscfg.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("worker: aws config: %w", err)
	}
	idStore := dynamostore.NewIdentity(dynamodb.NewFromConfig(cfg), prefix+"_identity")
	return webhook.NewConsumer(set, idStore.WebhookHistory(), webhook.ConsumerOptions{}), nil
}
