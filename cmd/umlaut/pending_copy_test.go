package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

const pendingCopyModel = "collections:\n  articles:\n    fields:\n      title: {type: text, required: true}\n"

// seedPendingCopy stores a published record whose public copy was never written.
func seedPendingCopy(t *testing.T, model *schema.Model, repo content.Repository) string {
	t.Helper()
	svc := content.NewService(model, repo)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Pending"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	job := content.PublicSyncJob{Type: "articles", ID: rec.ID, Version: 1}
	if err = repo.(content.PublicSyncRepository).PutPublicSync(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	return filepath.Join("articles", rec.ID+".json")
}

func TestScheduleLoop_RetriesPendingPublicCopies(t *testing.T) {
	model, err := schema.Load([]byte(pendingCopyModel))
	if err != nil {
		t.Fatal(err)
	}
	repo, dir := content.NewMemoryRepository(), t.TempDir()
	object := filepath.Join(dir, seedPendingCopy(t, model, repo))
	svc := content.NewService(model, repo)
	svc.SetPublisher(snapshot.New(snapshot.DirSink{Dir: dir}, snapshot.WithModel(model)))

	loop := startScheduleLoop(context.Background(), svc, 20*time.Millisecond)
	defer loop.Stop()
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err = os.Stat(object); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the loop did not write the pending public copy")
		}
	}
}

func TestRunWorker_SchedulesRetriesPendingPublicCopies(t *testing.T) {
	dir := t.TempDir()
	schemaPath, dbPath, snapDir := filepath.Join(dir, "model.yaml"), filepath.Join(dir, "w.db"), filepath.Join(dir, "snap")
	if err := os.WriteFile(schemaPath, []byte(pendingCopyModel), 0o600); err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(pendingCopyModel))
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlitestore.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	object := seedPendingCopy(t, model, store)
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	env := func(key string) string {
		if key == "UMLAUT_MEDIA_PATH" {
			return filepath.Join(dir, "media")
		}
		return ""
	}
	if err = runWorker([]string{"schedules", "--schema", schemaPath, "--db", dbPath, "--snapshot-dir", snapDir}, env, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(snapDir, object)); err != nil {
		t.Fatalf("the worker run did not write the pending public copy: %v", err)
	}
}
