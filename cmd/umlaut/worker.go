package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

// runWorker implements non-HTTP worker CLI subcommands (ADR 0073): `umlaut worker schedules` applies
// one bounded batch of due scheduled publications and expiries, retries pending public copies and exits. Suitable for cron/CI runs.
func runWorker(args []string, getenv func(string) string, out io.Writer) error {
	if len(args) == 0 || args[0] != "schedules" {
		return fmt.Errorf("worker: expected subcommand schedules")
	}
	fs := flag.NewFlagSet("worker schedules", flag.ContinueOnError)
	schemaPath := fs.String("schema", "", "path to the content model YAML (required)")
	dbPath := fs.String("db", "", "SQLite file with the content records")
	dynamoPrefix := fs.String("dynamodb-prefix", "", "DynamoDB table prefix of the content records")
	snapshotDir := fs.String("snapshot-dir", "", "directory for the public snapshot")
	snapshotS3 := fs.String("snapshot-s3", "", "S3 bucket for the public snapshot")
	webhooksPath := fs.String("webhooks", getenv("UMLAUT_WEBHOOKS_PATH"), "path to webhooks YAML for public-change notifications")
	limit := fs.Int("limit", 50, "maximum number of due schedules to apply in this run")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *schemaPath == "" {
		return fmt.Errorf("worker schedules: --schema is required")
	}
	if *dbPath != "" && *dynamoPrefix != "" {
		return fmt.Errorf("worker schedules: use one of --db and --dynamodb-prefix")
	}
	if *dbPath == "" && *dynamoPrefix == "" {
		return fmt.Errorf("worker schedules: one of --db or --dynamodb-prefix is required")
	}
	ctx := context.Background()
	data, err := os.ReadFile(*schemaPath)
	if err != nil {
		return err
	}
	model, err := schema.Load(data)
	if err != nil {
		return fmt.Errorf("worker schedules: model: %w", err)
	}
	sink, err := newSnapshotSink(ctx, *snapshotDir, *snapshotS3)
	if err != nil {
		return err
	}

	var (
		repo      content.Repository
		locker    content.Locker
		whHistory webhook.HistoryStore
		closeDB   func()
	)
	if *dbPath != "" {
		store, openErr := sqlitestore.Open(*dbPath)
		if openErr != nil {
			return openErr
		}
		repo = store
		whHistory = store.WebhookHistory()
		closeDB = func() { _ = store.Close() }
	} else {
		cStore, iStore, dynErr := openDynamoDB(ctx, *dynamoPrefix, model, false)
		if dynErr != nil {
			return dynErr
		}
		repo = cStore
		locker = dynamostore.NewWriteLock(iStore)
		whHistory = iStore.WebhookHistory()
		closeDB = func() {}
	}
	defer closeDB()

	svc := content.NewService(model, repo)
	if locker != nil {
		svc.SetLocker(locker)
	}
	if sink != nil {
		mediaSvc, mErr := newMedia(getenv, svc)
		if mErr != nil {
			return mErr
		}
		svc.SetPublisher(snapshot.New(sink, snapshot.WithModel(model),
			snapshot.WithMediaProvider(media.NewPublicAssetProvider(mediaSvc, getenv("UMLAUT_SNAPSHOT_PUBLIC_URL")))))
	}
	if *webhooksPath != "" {
		whSet, whErr := loadWebhookSet(*webhooksPath, getenv)
		if whErr != nil {
			return whErr
		}
		notifier, stopNotifier, nErr := newWebhookNotifier(ctx, whSet, whHistory, getenv)
		if nErr != nil {
			return nErr
		}
		defer func() { _ = stopNotifier() }()
		svc.SetChangeNotifier(notifier)
	}

	applied, runErr := svc.ApplyDueSchedules(ctx, time.Now().UTC(), *limit)
	_, _ = fmt.Fprintf(out, "applied %d due schedules\n", applied)
	return errors.Join(runErr, svc.ReconcilePublic(ctx))
}
