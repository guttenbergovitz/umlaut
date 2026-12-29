package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
	"github.com/guttenbergovitz/umlaut/internal/store/dynamostore"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

// runSchema implements non-HTTP operational CLI commands `umlaut schema apply` and
// `umlaut schema reconcile` (ADR 0071). They run from CI/release machines with deploy credentials and
// never bind an HTTP port or start background loops.
func runSchema(args []string, getenv func(string) string, out io.Writer) error {
	if len(args) == 0 || (args[0] != "apply" && args[0] != "reconcile") {
		return fmt.Errorf("schema: expected subcommand apply or reconcile")
	}
	sub := args[0]
	fs := flag.NewFlagSet("schema "+sub, flag.ContinueOnError)
	schemaPath := fs.String("schema", "", "path to the content model YAML (required)")
	dbPath := fs.String("db", "", "SQLite file")
	dynamoPrefix := fs.String("dynamodb-prefix", "", "DynamoDB table prefix")
	acceptBreaking := fs.Bool("accept-breaking", false, "apply: accept breaking schema changes and save baseline")
	snapshotDir := fs.String("snapshot-dir", "", "reconcile: directory for public snapshot")
	snapshotS3 := fs.String("snapshot-s3", "", "reconcile: S3 bucket for public snapshot")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *schemaPath == "" {
		return fmt.Errorf("schema %s: --schema is required", sub)
	}
	if (*dbPath == "") == (*dynamoPrefix == "") {
		return fmt.Errorf("schema %s: exactly one of --db or --dynamodb-prefix is required", sub)
	}
	data, err := os.ReadFile(*schemaPath)
	if err != nil {
		return fmt.Errorf("read schema: %w", err)
	}
	model, err := schema.Load(data)
	if err != nil {
		return fmt.Errorf("schema %s: %w", *schemaPath, err)
	}
	if sub == "apply" {
		return schemaApply(model, data, *dbPath, *dynamoPrefix, *acceptBreaking, out)
	}
	return schemaReconcile(model, *dbPath, *dynamoPrefix, *snapshotDir, *snapshotS3, getenv, out)
}

func schemaApply(model *schema.Model, data []byte, dbPath, dynamoPrefix string, acceptBreaking bool, out io.Writer) error {
	ctx := context.Background()
	if dbPath != "" {
		store, err := sqlitestore.Open(dbPath)
		if err != nil {
			return err
		}
		defer func() { _ = store.Close() }()
		// Gate check first: a refused breaking change writes neither indexes nor baseline.
		commit, gateErr := gateModel(store, model, data, acceptBreaking)
		if gateErr != nil {
			return gateErr
		}
		if err := store.EnsureIndexes(ctx, model); err != nil {
			return fmt.Errorf("access pattern indexes: %w", err)
		}
		if err := commit(); err != nil {
			return fmt.Errorf("save baseline: %w", err)
		}
		_, _ = fmt.Fprintf(out, "schema apply ok on SQLite %s (baseline saved)\n", dbPath)
		return nil
	}

	cfg, err := awscfg.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("aws config: %w", err)
	}
	client := dynamodb.NewFromConfig(cfg)
	cStore := dynamostore.New(client, dynamoPrefix, model)
	report, err := cStore.EnsureSchema(ctx)
	if err != nil {
		return err
	}
	if len(report.CreatedTables) > 0 {
		_, _ = fmt.Fprintf(out, "created tables: %s\n", strings.Join(report.CreatedTables, ", "))
	}
	if len(report.AddedGSIs) > 0 {
		_, _ = fmt.Fprintf(out, "added and backfilled GSIs (ACTIVE): %s\n", strings.Join(report.AddedGSIs, ", "))
	}
	if len(report.CreatedTables) == 0 && len(report.AddedGSIs) == 0 {
		_, _ = fmt.Fprintln(out, "tables and declared GSIs already present and ACTIVE (no changes)")
	}
	commit, gateErr := gateModel(cStore, model, data, acceptBreaking)
	if gateErr != nil {
		return gateErr
	}
	if err := commit(); err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	_, _ = fmt.Fprintln(out, "baseline saved")
	return nil
}

func schemaReconcile(model *schema.Model, dbPath, dynamoPrefix, snapshotDir, snapshotS3 string, getenv func(string) string, out io.Writer) error {
	ctx := context.Background()
	var (
		repo    content.Repository
		locker  content.Locker
		closeDB func()
	)
	if dbPath != "" {
		store, err := sqlitestore.Open(dbPath)
		if err != nil {
			return err
		}
		repo = store
		closeDB = func() { _ = store.Close() }
	} else {
		cfg, err := awscfg.LoadDefaultConfig(ctx)
		if err != nil {
			return err
		}
		client := dynamodb.NewFromConfig(cfg)
		cStore := dynamostore.New(client, dynamoPrefix, model)
		iStore := dynamostore.NewIdentity(client, dynamoPrefix+"_identity")
		repo = cStore
		locker = dynamostore.NewWriteLock(iStore)
		closeDB = func() {}
	}
	defer closeDB()

	svc := content.NewService(model, repo)
	if locker != nil {
		svc.SetLocker(locker)
	}
	sink, err := newSnapshotSink(ctx, snapshotDir, snapshotS3)
	if err != nil {
		return err
	}
	if sink != nil {
		mediaSvc, mErr := newMedia(getenv, svc)
		if mErr != nil {
			return mErr
		}
		svc.SetPublisher(snapshot.New(sink, snapshot.WithModel(model),
			snapshot.WithMediaProvider(media.NewPublicAssetProvider(mediaSvc, getenv("UMLAUT_SNAPSHOT_PUBLIC_URL")))))
	}

	// Both methods take the installation write lock internally (cross-instance on DynamoDB); run
	// sequentially so we never nest the non-reentrant lock.
	if sink != nil {
		if syncErr := svc.SyncPublic(ctx); syncErr != nil {
			return fmt.Errorf("SyncPublic: %w", syncErr)
		}
	}
	conflicts, err := svc.ClaimExisting(ctx)
	if err != nil {
		return fmt.Errorf("ClaimExisting: %w", err)
	}
	for _, c := range conflicts {
		_, _ = fmt.Fprintf(out, "slug conflict: %s\n", c)
	}
	_, _ = fmt.Fprintf(out, "reconcile ok: snapshot=%t types=%d slug_conflicts=%d\n", sink != nil, len(svc.TypeNames()), len(conflicts))
	return nil
}
