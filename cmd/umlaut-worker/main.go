// Command umlaut-worker is the non-HTTP Lambda entry point packaged next to the server binary and
// run without the Lambda Web Adapter layer (ADR 0074, ADR 0073). It handles SQS webhook batches and
// EventBridge {"task":"schedules"} invocations for scheduled publication and expiry.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/media/s3store"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func main() {
	lambda.Start(dispatch)
}

// dispatch routes one raw Lambda event: SQS batches go to the webhook consumer and task envelopes
// with {"task":"schedules"} run due scheduled publications and expiries and
// retry pending public copies (ADR 0070).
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
	var taskEnv struct {
		Task string `json:"task"`
	}
	if err := json.Unmarshal(raw, &taskEnv); err == nil && taskEnv.Task == "schedules" {
		svc, serr := schedulesService(ctx)
		if serr != nil {
			return nil, serr
		}
		applied, runErr := svc.ApplyDueSchedules(ctx, timeNowUTC(), 50)
		return map[string]int{"applied": applied}, errors.Join(runErr, svc.ReconcilePublic(ctx))
	}
	return nil, errors.New("unsupported worker event")
}

var (
	schedOnce       sync.Once
	schedServiceVal *content.Service
	schedInitErr    error
	// schedulesServiceFn allows tests to substitute a prebuilt local service without AWS calls.
	schedulesServiceFn = buildSchedulesService
	timeNowUTC         = func() time.Time { return time.Now().UTC() }
)

func schedulesService(ctx context.Context) (*content.Service, error) {
	schedOnce.Do(func() {
		schedServiceVal, schedInitErr = schedulesServiceFn(ctx)
	})
	return schedServiceVal, schedInitErr
}

func buildSchedulesService(ctx context.Context) (*content.Service, error) {
	prefix := os.Getenv("UMLAUT_DYNAMODB_PREFIX")
	if prefix == "" {
		return nil, errors.New("worker: UMLAUT_DYNAMODB_PREFIX is required")
	}
	schemaPath := os.Getenv("UMLAUT_SCHEMA_PATH")
	if schemaPath == "" {
		schemaPath = "content-types.yaml"
	}
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		return nil, fmt.Errorf("worker: read model: %w", err)
	}
	model, err := schema.Load(data)
	if err != nil {
		return nil, err
	}
	cfg, err := awscfg.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("worker: aws config: %w", err)
	}
	dynClient := dynamodb.NewFromConfig(cfg)
	cStore := dynamostore.New(dynClient, prefix, model)
	iStore := dynamostore.NewIdentity(dynClient, prefix+"_identity")
	svc := content.NewService(model, cStore)
	svc.SetLocker(dynamostore.NewWriteLock(iStore))
	if bucket := os.Getenv("UMLAUT_SNAPSHOT_BUCKET"); bucket != "" {
		s3Client := s3.NewFromConfig(cfg, func(o *s3.Options) { o.UsePathStyle = true })
		sink := snapshot.S3Sink{API: s3Client, Bucket: bucket}
		mediaSvc, mErr := workerMediaService(svc, s3Client)
		if mErr != nil {
			return nil, mErr
		}
		svc.SetPublisher(snapshot.New(sink, snapshot.WithModel(model),
			snapshot.WithMediaProvider(media.NewPublicAssetProvider(mediaSvc, os.Getenv("UMLAUT_SNAPSHOT_PUBLIC_URL")))))
	}
	if queueURL := os.Getenv("UMLAUT_WEBHOOK_QUEUE_URL"); queueURL != "" {
		whPath := os.Getenv("UMLAUT_WEBHOOKS_PATH")
		if whPath == "" {
			whPath = "webhooks.yaml"
		}
		whData, readErr := os.ReadFile(whPath)
		switch {
		case readErr == nil:
			set, loadErr := webhook.Load(whData, os.Getenv)
			if loadErr != nil {
				return nil, loadErr
			}
			sqsClient := sqs.NewFromConfig(cfg)
			disp, nErr := webhook.NewSQS(set, sqsClient, queueURL, iStore.WebhookHistory())
			if nErr != nil {
				return nil, nErr
			}
			svc.SetChangeNotifier(disp)
		case errors.Is(readErr, os.ErrNotExist):
			// Webhooks file not packed: scheduled publish still updates the snapshot.
		default:
			return nil, readErr
		}
	}
	return svc, nil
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

func workerMediaService(svc *content.Service, s3Client *s3.Client) (*media.Service, error) {
	presets := media.DefaultPresets()
	presetPath := os.Getenv("UMLAUT_MEDIA_PRESETS")
	if presetPath == "" {
		presetPath = "media-presets.yaml"
	}
	if raw, err := os.ReadFile(presetPath); err == nil {
		loaded, lerr := media.LoadPresets(raw)
		if lerr != nil {
			return nil, lerr
		}
		presets = loaded
	}
	cacheDir := filepath.Join(os.TempDir(), "media", "cache")
	d, err := derive.New(derive.Config{CacheDir: cacheDir, Presets: presets, MaxConcurrent: 2})
	if err != nil {
		return nil, err
	}
	var orig media.Store = media.DiskStore{Dir: filepath.Join(os.TempDir(), "media", "originals")}
	if bucket := os.Getenv("UMLAUT_MEDIA_S3_BUCKET"); bucket != "" {
		orig = s3store.New(s3Client, bucket, os.Getenv("UMLAUT_MEDIA_S3_PREFIX"))
	}
	return media.New(svc, orig, 20<<20, media.WithDeriver(d)), nil
}
