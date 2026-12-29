package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

func TestDispatch_SchedulesTaskAppliesDuePinnedRevision(t *testing.T) {
	model, err := schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Pinned at schedule time"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Minute)
	_, err = svc.SetSchedule(t.Context(), "articles", rec.ID, &past, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Edit draft after scheduling: pinned revision is still what must be published.
	_, err = svc.Update(t.Context(), "articles", rec.ID, map[string]any{"title": "Later draft edit"})
	if err != nil {
		t.Fatal(err)
	}

	origFn := schedulesServiceFn
	defer func() { schedulesServiceFn = origFn }()
	schedulesServiceFn = func(context.Context) (*content.Service, error) { return svc, nil }
	schedOnce = sync.Once{}

	out, err := dispatch(t.Context(), json.RawMessage(`{"task":"schedules"}`))
	if err != nil {
		t.Fatalf("dispatch schedules: %v", err)
	}
	res, ok := out.(map[string]int)
	if !ok || res["applied"] != 1 {
		t.Fatalf("dispatch returned %#v, want applied:1", out)
	}
	got, err := svc.Get(t.Context(), "articles", rec.ID, false)
	if err != nil || !got.Published || got.Live["title"] != "Pinned at schedule time" || got.Data["title"] != "Later draft edit" {
		t.Fatalf("scheduled publish result = %+v err=%v", got, err)
	}
}

func TestDispatch_SchedulesTaskRetriesPendingPublicCopies(t *testing.T) {
	model, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text, required: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	repo, dir := content.NewMemoryRepository(), t.TempDir()
	svc := content.NewService(model, repo)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Pending"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if err = repo.PutPublicSync(t.Context(), content.PublicSyncJob{Type: "articles", ID: rec.ID, Version: 1}); err != nil {
		t.Fatal(err)
	}
	svc.SetPublisher(snapshot.New(snapshot.DirSink{Dir: dir}, snapshot.WithModel(model)))

	origFn := schedulesServiceFn
	defer func() { schedulesServiceFn = origFn }()
	schedulesServiceFn = func(context.Context) (*content.Service, error) { return svc, nil }
	schedOnce = sync.Once{}

	if _, err = dispatch(t.Context(), json.RawMessage(`{"task":"schedules"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "articles", rec.ID+".json")); err != nil {
		t.Fatalf("the worker did not write the pending public copy: %v", err)
	}
}
