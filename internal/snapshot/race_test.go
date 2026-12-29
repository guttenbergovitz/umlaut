package snapshot_test

import (
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

// twoProcesses returns two services on one repository and one sink, as the server and the worker Lambda are.
func twoProcesses(t *testing.T) (server, worker *content.Service, repo *content.MemoryRepository, sink *memVersionedSink) {
	t.Helper()
	model := localisedModel(t)
	repo, sink = content.NewMemoryRepository(), newMemVersionedSink()
	server, worker = content.NewService(model, repo), content.NewService(model, repo)
	server.SetPublisher(snapshot.New(sink, snapshot.WithModel(model)))
	worker.SetPublisher(snapshot.New(sink, snapshot.WithModel(model)))
	return server, worker, repo, sink
}

func TestReconcile_UnpublishDuringOlderWriteLeavesNoPublicObject(t *testing.T) {
	server, worker, repo, sink := twoProcesses(t)
	ctx := t.Context()
	// Published without a publisher: the public copy is still pending.
	seeder := content.NewService(localisedModel(t), repo)
	rec, err := seeder.Create(ctx, "pages", map[string]any{"title": "Withdrawn"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = seeder.Publish(ctx, "pages", rec.ID); err != nil {
		t.Fatal(err)
	}
	if err = repo.PutPublicSync(ctx, content.PublicSyncJob{Type: "pages", ID: rec.ID, Version: 1}); err != nil {
		t.Fatal(err)
	}

	interleaved := false
	sink.onPut = func(key string, _ *memVersionedSink) {
		if interleaved || key != "pages/"+rec.ID+".json" {
			return
		}
		interleaved = true
		if _, unErr := server.Unpublish(ctx, "pages", rec.ID); unErr != nil {
			t.Errorf("Unpublish: %v", unErr)
		}
	}
	if err = worker.ReconcilePublic(ctx); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".json", ".md"} {
		if sink.has("pages/" + rec.ID + ext) {
			t.Errorf("unpublished record is public again: %s", ext)
		}
	}
	if ids := indexIDs(t, sink); slices.Contains(ids, rec.ID) {
		t.Errorf("index still lists the unpublished record: %v", ids)
	}
}

func TestReconcile_RepublishDuringOlderRemovalKeepsRecordInIndex(t *testing.T) {
	server, worker, _, sink := twoProcesses(t)
	ctx := t.Context()
	rec, err := server.Create(ctx, "pages", map[string]any{"title": "Back"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = server.Publish(ctx, "pages", rec.ID); err != nil {
		t.Fatal(err)
	}
	interleaved := false
	sink.onPut = func(key string, _ *memVersionedSink) {
		if interleaved || key != "pages/index.json" {
			return
		}
		interleaved = true
		if _, pubErr := server.Publish(ctx, "pages", rec.ID); pubErr != nil {
			t.Errorf("Publish: %v", pubErr)
		}
	}
	if _, err = worker.Unpublish(ctx, "pages", rec.ID); err != nil {
		t.Fatal(err)
	}
	if !sink.has("pages/" + rec.ID + ".json") {
		t.Error("republished record has no public object")
	}
	if ids := indexIDs(t, sink); !slices.Contains(ids, rec.ID) {
		t.Errorf("index lost the republished record: %v", ids)
	}
}
