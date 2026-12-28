package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func TestScheduleLoop_RunsDueAndStopsCleanlyWithoutGoroutineLeak(t *testing.T) {
	model, err := schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Due"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Minute)
	_, err = svc.SetSchedule(t.Context(), "articles", rec.ID, &past, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	loop := startScheduleLoop(context.Background(), svc, 20*time.Millisecond)

	// Immediate start-up pass (or a fast 20 ms tick) publishes the overdue record.
	deadline := time.Now().Add(3 * time.Second)
	for {
		got, gErr := svc.Get(t.Context(), "articles", rec.ID, false)
		if gErr == nil && got.Published {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("loop did not publish the overdue record")
		}
		time.Sleep(5 * time.Millisecond)
	}
	loop.Stop()

	// After Stop, a new overdue record must NOT be published: proves the goroutine exited.
	rec2, err := svc.Create(t.Context(), "articles", map[string]any{"title": "After stop"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetSchedule(t.Context(), "articles", rec2.ID, &past, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	after, err := svc.Get(t.Context(), "articles", rec2.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if after.Published {
		t.Fatal("schedule loop kept running after Stop")
	}
}

func TestBuildApp_LocalSchedulerPublishesOverdueAtStartupAndSendsWebhook(t *testing.T) {
	notifyCh := make(chan webhook.Payload, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p webhook.Payload
		_ = json.NewDecoder(r.Body).Decode(&p)
		notifyCh <- p
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dir := t.TempDir()
	whPath := filepath.Join(dir, "webhooks.yaml")
	_ = os.WriteFile(whPath, []byte("webhooks:\n  - name: build\n    url: "+srv.URL+"\n    secret: s3cret-hmac-value\n"), 0o600)
	dbFile := filepath.Join(dir, "umlaut.db")

	// Seed a draft pinned for a past time in SQLite and close it.
	rawModel, _ := os.ReadFile("../../contracts/content-types.example.yaml")
	model, err := schema.Load(rawModel)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlitestore.Open(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	seedSvc := content.NewService(model, store)
	seed, err := seedSvc.Create(t.Context(), "articles", map[string]any{"title": "Publish me on boot"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Minute)
	_, err = seedSvc.SetSchedule(t.Context(), "articles", seed.ID, &past, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Close()
	if err != nil {
		t.Fatal(err)
	}

	env := func(key string) string {
		if key == "UMLAUT_ADMIN_TOKEN" {
			return strongToken
		}
		return ""
	}
	a, err := buildApp([]string{
		"--schema", "../../contracts/content-types.example.yaml",
		"--db", dbFile, "--snapshot-dir", filepath.Join(dir, "snap"), "--webhooks", whPath,
	}, env)
	if err != nil {
		t.Fatal(err)
	}
	defer a.cleanup()

	select {
	case ev := <-notifyCh:
		if ev.Event != "record.published" || ev.ID != seed.ID {
			t.Fatalf("unexpected webhook event: %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("local serve startup scheduler did not publish the overdue item or emit its webhook")
	}
}

func TestRunWorker_SchedulesSubcommandAppliesOnSQLiteAndValidatesFlags(t *testing.T) {
	var out strings.Builder
	err := runWorker([]string{"schedules", "--schema", "../../contracts/content-types.example.yaml"}, func(string) string { return "" }, &out)
	if err == nil {
		t.Fatal("runWorker without --db/--dynamodb-prefix must fail")
	}

	dir := t.TempDir()
	dbFile := filepath.Join(dir, "w.db")
	schemaPath := "../../contracts/content-types.example.yaml"
	rawModel, _ := os.ReadFile(schemaPath)
	model, err := schema.Load(rawModel)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlitestore.Open(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, store)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "From CLI"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Minute)
	_, err = svc.SetSchedule(t.Context(), "articles", rec.ID, &past, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Close()
	if err != nil {
		t.Fatal(err)
	}

	out.Reset()
	err = runWorker([]string{"schedules", "--schema", schemaPath, "--db", dbFile}, func(string) string { return "" }, &out)
	if err != nil {
		t.Fatalf("runWorker schedules: %v", err)
	}
	if !strings.Contains(out.String(), "applied 1") {
		t.Fatalf("worker output = %q, want applied 1", out.String())
	}
	checkStore, err := sqlitestore.Open(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = checkStore.Close() }()
	got, err := content.NewService(model, checkStore).Get(t.Context(), "articles", rec.ID, false)
	if err != nil || !got.Published {
		t.Fatalf("record not published by CLI worker: %+v err=%v", got, err)
	}
}
