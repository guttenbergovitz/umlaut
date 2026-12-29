package main

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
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
