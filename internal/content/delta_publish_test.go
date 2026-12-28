package content_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

type deltaBatch struct {
	typ     string
	changes []content.DeltaChange
}

type spyDeltaPublisher struct {
	mu      sync.Mutex
	syncs   int
	batches []deltaBatch
	fail    bool
	onDelta func()
}

func (p *spyDeltaPublisher) Sync(_ context.Context, _ string, _ []content.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.syncs++
	return nil
}

func (p *spyDeltaPublisher) ApplyDelta(_ context.Context, typ string, changes []content.DeltaChange) error {
	if p.onDelta != nil {
		p.onDelta()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		return errors.New("public bucket unavailable")
	}
	cloned := append([]content.DeltaChange(nil), changes...)
	p.batches = append(p.batches, deltaBatch{typ: typ, changes: cloned})
	return nil
}

func (p *spyDeltaPublisher) setFail(fail bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fail = fail
}

func (p *spyDeltaPublisher) lastBatch() (deltaBatch, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.batches) == 0 {
		return deltaBatch{}, false
	}
	return p.batches[len(p.batches)-1], true
}

func (p *spyDeltaPublisher) syncCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.syncs
}

func newDeltaService(t *testing.T) (*content.Service, *content.MemoryRepository, *spyDeltaPublisher) {
	t.Helper()
	model, err := schema.Load([]byte(`
collections:
  articles:
    fields:
      title: {type: text, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	repo := content.NewMemoryRepository()
	svc := content.NewService(model, repo)
	spy := &spyDeltaPublisher{}
	svc.SetPublisher(spy)
	return svc, repo, spy
}

func pendingJobs(t *testing.T, repo *content.MemoryRepository) []content.PublicSyncJob {
	t.Helper()
	psr, ok := interface{}(repo).(content.PublicSyncRepository)
	if !ok {
		t.Fatal("MemoryRepository does not implement PublicSyncRepository")
	}
	jobs, err := psr.PendingPublicSync(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func TestPublish_AppliesDeltaWithoutFullSyncAndClearsMarker(t *testing.T) {
	svc, repo, spy := newDeltaService(t)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := svc.Publish(t.Context(), "articles", rec.ID)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if pub.PublicPending {
		t.Fatal("successful delta left PublicPending set")
	}
	if spy.syncCount() != 0 {
		t.Fatalf("Publish called full Sync %d times, want 0", spy.syncCount())
	}
	batch, ok := spy.lastBatch()
	if !ok || batch.typ != "articles" || len(batch.changes) != 1 {
		t.Fatalf("delta batches = %+v", spy.batches)
	}
	ch := batch.changes[0]
	if ch.ID != rec.ID || ch.Record == nil || ch.Record.Data["title"] != "Hello" || ch.Version <= 0 {
		t.Fatalf("unexpected delta change: %+v", ch)
	}
	if jobs := pendingJobs(t, repo); len(jobs) != 0 {
		t.Fatalf("dirty markers remain after successful delta: %+v", jobs)
	}
}

func TestPublish_FailedDeltaStillCommitsAndRetriesOnNextPublishAndReconcile(t *testing.T) {
	svc, repo, spy := newDeltaService(t)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "One"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Two"})
	if err != nil {
		t.Fatal(err)
	}
	spy.setFail(true)
	pub, err := svc.Publish(t.Context(), "articles", rec.ID)
	if err != nil {
		t.Fatalf("Publish must not fail on S3 error, got %v", err)
	}
	if !pub.Published || !pub.PublicPending {
		t.Fatalf("failed delta response = published:%v pending:%v, want true/true", pub.Published, pub.PublicPending)
	}
	jobs := pendingJobs(t, repo)
	if len(jobs) != 1 || jobs[0].ID != rec.ID || jobs[0].Version <= 0 {
		t.Fatalf("pending jobs after failed delta = %+v", jobs)
	}

	// Unpublish replaces the pending job with a removal at a newer version.
	unpub, err := svc.Unpublish(t.Context(), "articles", rec.ID)
	if err != nil || unpub.Published || !unpub.PublicPending {
		t.Fatalf("Unpublish = (%+v, %v)", unpub, err)
	}
	jobs = pendingJobs(t, repo)
	if len(jobs) != 1 || !jobs[0].Remove || jobs[0].Version <= 0 {
		t.Fatalf("unpublish dirty marker = %+v", jobs)
	}

	// A later publish drains the backlog once S3 recovers.
	spy.setFail(false)
	if _, err := svc.Publish(t.Context(), "articles", other.ID); err != nil {
		t.Fatal(err)
	}
	if jobs := pendingJobs(t, repo); len(jobs) != 0 {
		t.Fatalf("backlog not drained by subsequent publish: %+v", jobs)
	}
	batch, _ := spy.lastBatch()
	seenRemove := false
	for _, ch := range batch.changes {
		if ch.ID == rec.ID && ch.Record == nil {
			seenRemove = true
		}
	}
	if !seenRemove {
		t.Fatalf("drained backlog did not deliver pending unpublish removal: %+v", batch.changes)
	}
}

func TestPublish_DeltaRunsOutsideContentWriteLock(t *testing.T) {
	svc, _, spy := newDeltaService(t)
	r1, err := svc.Create(t.Context(), "articles", map[string]any{"title": "One"})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Two"})
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	spy.onDelta = func() {
		once.Do(func() {
			close(entered)
			select {
			case <-release:
			case <-time.After(3 * time.Second):
			}
		})
	}

	type pubResult struct {
		rec content.Record
		err error
	}
	pubCh := make(chan pubResult, 1)
	go func() {
		rec, err := svc.Publish(t.Context(), "articles", r1.ID)
		pubCh <- pubResult{rec: rec, err: err}
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("delta never started")
	}

	updated := make(chan error, 1)
	go func() {
		_, err := svc.Update(t.Context(), "articles", r2.ID, map[string]any{"title": "Two edited"})
		updated <- err
	}()
	select {
	case err := <-updated:
		if err != nil {
			t.Fatalf("Update failed: %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("Update was blocked by public S3 I/O holding the content write lock")
	}
	close(release)
	select {
	case res := <-pubCh:
		if res.err != nil {
			t.Fatalf("Publish failed: %v", res.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Publish did not finish after release")
	}
}

func TestDeleteAndTrash_ApplyRemovalDeltaAndTombstoneOnFailure(t *testing.T) {
	svc, repo, spy := newDeltaService(t)
	r1, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Trash me"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "articles", r1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Trash(t.Context(), "articles", r1.ID); err != nil {
		t.Fatalf("Trash: %v", err)
	}
	batch, _ := spy.lastBatch()
	if len(batch.changes) != 1 || batch.changes[0].Record != nil {
		t.Fatalf("Trash delta = %+v, want one removal", batch.changes)
	}

	r2, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Delete me"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(t.Context(), "articles", r2.ID); err != nil {
		t.Fatal(err)
	}
	spy.setFail(true)
	if err := svc.Delete(t.Context(), "articles", r2.ID); err != nil {
		t.Fatalf("Delete must commit even when public removal fails: %v", err)
	}
	jobs := pendingJobs(t, repo)
	if len(jobs) != 1 || jobs[0].ID != r2.ID || !jobs[0].Remove {
		t.Fatalf("hard delete tombstone = %+v", jobs)
	}
	spy.setFail(false)
	if err := svc.ReconcilePublic(t.Context()); err != nil {
		t.Fatalf("ReconcilePublic: %v", err)
	}
	if jobs := pendingJobs(t, repo); len(jobs) != 0 {
		t.Fatalf("ReconcilePublic left jobs: %+v", jobs)
	}
}

func TestSyncPublic_FullReconcileClearsPendingMarkers(t *testing.T) {
	svc, repo, spy := newDeltaService(t)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "One"})
	if err != nil {
		t.Fatal(err)
	}
	spy.setFail(true)
	if _, err := svc.Publish(t.Context(), "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	spy.setFail(false)
	if err := svc.SyncPublic(t.Context()); err != nil {
		t.Fatalf("SyncPublic: %v", err)
	}
	if spy.syncCount() == 0 {
		t.Fatal("SyncPublic did not run full reconciliation Sync")
	}
	if jobs := pendingJobs(t, repo); len(jobs) != 0 {
		t.Fatalf("SyncPublic left pending markers: %+v", jobs)
	}
}
