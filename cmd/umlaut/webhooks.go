package main

import (
	"context"
	"fmt"
	"os"
	"time"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func loadWebhookSet(path string, getenv func(string) string) (*webhook.Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read webhooks: %w", err)
	}
	set, err := webhook.Load(data, getenv)
	if err != nil {
		return nil, fmt.Errorf("webhooks %s: %w", path, err)
	}
	return set, nil
}

// newWebhookNotifier picks SQS handoff when UMLAUT_WEBHOOK_QUEUE_URL is set (Lambda) and a bounded
// local worker pool otherwise (SQLite/memory). stop drains the local pool before the store closes.
func newWebhookNotifier(ctx context.Context, set *webhook.Set, history webhook.HistoryStore, getenv func(string) string) (content.ChangeNotifier, func() error, error) {
	if queueURL := getenv("UMLAUT_WEBHOOK_QUEUE_URL"); queueURL != "" {
		cfg, err := awscfg.LoadDefaultConfig(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("webhook SQS config: %w", err)
		}
		disp, err := webhook.NewSQS(set, sqs.NewFromConfig(cfg), queueURL, history)
		if err != nil {
			return nil, nil, err
		}
		return disp, func() error { return nil }, nil
	}
	local := webhook.NewLocal(ctx, set, history, webhook.LocalOptions{})
	return local, func() error {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return local.Close(cctx)
	}, nil
}
