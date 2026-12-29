package content_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

var errThrottled = errors.New("throttled")

// failingGetRepo fails Get for one record ID, as a throttled database does.
type failingGetRepo struct {
	*content.MemoryRepository
	failID string
}

func (r *failingGetRepo) Get(ctx context.Context, typ, id string) (content.Record, error) {
	if id == r.failID {
		return content.Record{}, errThrottled
	}
	return r.MemoryRepository.Get(ctx, typ, id)
}

func newFailingGetService(t *testing.T) (*content.Service, *failingGetRepo, *spyDeltaPublisher) {
	t.Helper()
	model, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text, required: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	repo := &failingGetRepo{MemoryRepository: content.NewMemoryRepository()}
	svc := content.NewService(model, repo)
	spy := &spyDeltaPublisher{}
	svc.SetPublisher(spy)
	return svc, repo, spy
}

func TestSchedule_ReadErrorKeepsDueEntryForRetry(t *testing.T) {
	svc, repo, _ := newFailingGetService(t)
	ctx := t.Context()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Due"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(time.Hour)
	if _, err = svc.SetSchedule(ctx, "articles", rec.ID, &due, nil, 0); err != nil {
		t.Fatal(err)
	}

	repo.failID = rec.ID
	if n, runErr := svc.ApplyDueSchedules(ctx, due.Add(time.Second), 10); n != 0 || !errors.Is(runErr, errThrottled) {
		t.Fatalf("run with read error = (%d, %v), want 0 applied and the read error", n, runErr)
	}
	repo.failID = ""
	if n, runErr := svc.ApplyDueSchedules(ctx, due.Add(time.Minute), 10); n != 1 || runErr != nil {
		t.Fatalf("retry = (%d, %v), want 1 applied", n, runErr)
	}
}

func TestReconcilePublic_ReadErrorKeepsMarkerAndNeverRemovesPublishedRecord(t *testing.T) {
	svc, repo, spy := newFailingGetService(t)
	ctx := t.Context()
	spy.setFail(true)
	var ids []string
	for _, title := range []string{"Unreadable", "Readable"} {
		rec, err := svc.Create(ctx, "articles", map[string]any{"title": title})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, rec.ID)
	}
	spy.setFail(false)

	repo.failID = ids[0]
	if err := svc.ReconcilePublic(ctx); err == nil {
		t.Fatal("ReconcilePublic hid the read error")
	}
	batch, ok := spy.lastBatch()
	if !ok || len(batch.changes) != 1 || batch.changes[0].ID != ids[1] || batch.changes[0].Record == nil {
		t.Fatalf("batch = %+v, want only the readable record", batch)
	}
	if jobs := pendingJobs(t, repo.MemoryRepository); len(jobs) != 1 || jobs[0].ID != ids[0] {
		t.Fatalf("pending = %+v, want only the unreadable record", jobs)
	}

	repo.failID = ""
	if err := svc.ReconcilePublic(ctx); err != nil {
		t.Fatal(err)
	}
	batch, _ = spy.lastBatch()
	if len(batch.changes) != 1 || batch.changes[0].ID != ids[0] || batch.changes[0].Record == nil {
		t.Fatalf("retry batch = %+v, want the record itself", batch)
	}
	if jobs := pendingJobs(t, repo.MemoryRepository); len(jobs) != 0 {
		t.Fatalf("pending after retry = %+v", jobs)
	}
}

// failingListRepo fails to list pending jobs.
type failingListRepo struct{ *content.MemoryRepository }

func (failingListRepo) PendingPublicSync(context.Context, int) ([]content.PublicSyncJob, error) {
	return nil, errThrottled
}

func TestReconcilePublic_ReportsFailureToListPendingJobs(t *testing.T) {
	svc := content.NewService(&schema.Model{}, failingListRepo{content.NewMemoryRepository()})
	svc.SetPublisher(&spyDeltaPublisher{})
	if err := svc.ReconcilePublic(t.Context()); !errors.Is(err, errThrottled) {
		t.Fatalf("ReconcilePublic = %v, want the listing error", err)
	}
}

func TestReconcilePublic_ClearsMarkersPerBatchSoABacklogMakesProgress(t *testing.T) {
	svc, repo, spy := newFailingGetService(t)
	ctx := t.Context()
	const backlog = 60
	for i := range backlog {
		job := content.PublicSyncJob{Type: "articles", ID: fmt.Sprintf("r%03d", i), Version: 1, Remove: true}
		if err := repo.PutPublicSync(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	// The run is cut off after its first batch, as a worker Lambda timeout does.
	calls := 0
	spy.onDelta = func() {
		calls++
		spy.setFail(calls > 1)
	}
	if err := svc.ReconcilePublic(ctx); err == nil {
		t.Fatal("ReconcilePublic hid the failed batches")
	}
	if left := len(pendingJobs(t, repo.MemoryRepository)); left == 0 || left >= backlog {
		t.Fatalf("%d of %d markers left, want some cleared", left, backlog)
	}
}
