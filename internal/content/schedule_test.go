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

func ptrTime(t time.Time) *time.Time { return &t }

func newScheduleService(t *testing.T, workflow bool) (*content.Service, *content.MemoryRepository, *spyDeltaPublisher, *spyNotifier) {
	t.Helper()
	wf := ""
	if workflow {
		wf = "workflow: approval"
	}
	model, err := schema.Load([]byte(`
collections:
  articles:
    ` + wf + `
    fields:
      title: {type: text, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	repo := content.NewMemoryRepository()
	svc := content.NewService(model, repo)
	spy := &spyDeltaPublisher{}
	notifier := &spyNotifier{}
	svc.SetPublisher(spy)
	svc.SetChangeNotifier(notifier)
	return svc, repo, spy, notifier
}

func TestSchedule_PinsDraftAndPublishesPinnedWhileNewerDraftStaysDraft(t *testing.T) {
	svc, repo, spy, notifier := newScheduleService(t, false)
	ctx := context.Background()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Version 1"})
	if err != nil {
		t.Fatal(err)
	}
	pinSeq, err := svc.DraftRevision(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	schedRec, err := svc.SetSchedule(ctx, "articles", rec.ID, ptrTime(due), nil, 0)
	if err != nil {
		t.Fatalf("SetSchedule: %v", err)
	}
	if schedRec.Schedule == nil || schedRec.Schedule.PublishAt == nil || !schedRec.Schedule.PublishAt.Equal(due) || schedRec.Schedule.PinnedSeq != pinSeq || schedRec.Schedule.Version <= 0 {
		t.Fatalf("unexpected schedule: %+v", schedRec.Schedule)
	}
	if schedRec.Published || schedRec.Live != nil {
		t.Fatal("scheduling alone published the record")
	}
	if _, ok := spy.lastBatch(); ok {
		t.Fatal("scheduling alone wrote a snapshot delta")
	}
	if got := notifier.snapshot(); len(got) != 0 {
		t.Fatalf("scheduling alone emitted webhooks: %+v", got)
	}

	// Later draft edit must NOT change what gets published.
	_, err = svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "Version 2 draft"})
	if err != nil {
		t.Fatal(err)
	}
	still, err := svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if still.Schedule == nil || still.Schedule.PinnedSeq != pinSeq {
		t.Fatalf("draft update changed pinned schedule: %+v", still.Schedule)
	}
	// Stored record carries schedule; revisions carry schedule snapshot.
	revs, err := repo.Revisions(ctx, "articles", rec.ID)
	if err != nil || len(revs) == 0 {
		t.Fatal(err)
	}
	if revs[len(revs)-1].Schedule == nil || revs[len(revs)-1].Schedule.PinnedSeq != pinSeq {
		t.Fatalf("revision did not carry schedule snapshot: %+v", revs[len(revs)-1].Schedule)
	}

	n, err := svc.ApplyDueSchedules(ctx, due.Add(time.Second), 10)
	if err != nil || n != 1 {
		t.Fatalf("ApplyDueSchedules = (%d, %v), want 1 applied", n, err)
	}
	got, err := svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Published || got.Live["title"] != "Version 1" {
		t.Fatalf("public live = %v, want pinned Version 1 (got %+v)", got.Live, got)
	}
	if got.Data["title"] != "Version 2 draft" {
		t.Fatalf("newer draft in Data was overwritten: %v", got.Data["title"])
	}
	if got.Schedule == nil || got.Schedule.PublishAt != nil {
		t.Fatalf("publish deadline was not cleared after execution: %+v", got.Schedule)
	}

	// Applying again is a no-op: exactly one publish delta and one published webhook.
	events := notifier.snapshot()
	pubEvents := 0
	for _, ev := range events {
		if ev.Event == content.ChangePublished {
			pubEvents++
		}
	}
	if pubEvents != 1 {
		t.Fatalf("expected exactly 1 record.published webhook, got %d", pubEvents)
	}
	n, err = svc.ApplyDueSchedules(ctx, due.Add(2*time.Second), 10)
	if err != nil || n != 0 {
		t.Fatalf("second ApplyDueSchedules = (%d, %v), want 0", n, err)
	}
}

func TestSchedule_ExpiryWinsAfterDowntimeAndKeepsFutureExpiryAfterPublish(t *testing.T) {
	svc, _, _, notifier := newScheduleService(t, false)
	ctx := context.Background()
	nowBase := time.Now().UTC().Add(time.Hour)

	// Case A: both publish and expire pass during downtime -> expiry wins, never published.
	r1, err := svc.Create(ctx, "articles", map[string]any{"title": "Short lived"})
	if err != nil {
		t.Fatal(err)
	}
	pubAt := nowBase
	expAt := nowBase.Add(10 * time.Minute)
	_, err = svc.SetSchedule(ctx, "articles", r1.ID, ptrTime(pubAt), ptrTime(expAt), 0)
	if err != nil {
		t.Fatal(err)
	}
	n, err := svc.ApplyDueSchedules(ctx, expAt.Add(time.Minute), 10)
	if err != nil || n != 1 {
		t.Fatalf("ApplyDueSchedules downtime = (%d, %v)", n, err)
	}
	got, err := svc.Get(ctx, "articles", r1.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Published || got.Live != nil {
		t.Fatalf("expired-during-downtime record is public: %+v", got)
	}
	for _, ev := range notifier.snapshot() {
		if ev.ID == r1.ID && ev.Event == content.ChangePublished {
			t.Fatal("expired-during-downtime record emitted record.published")
		}
	}

	// Case B: publish at T1 runs on time and keeps future expire_at; expiry at T2 unpublishes.
	r2, err := svc.Create(ctx, "articles", map[string]any{"title": "Two phase"})
	if err != nil {
		t.Fatal(err)
	}
	p2 := nowBase.Add(2 * time.Hour)
	e2 := nowBase.Add(3 * time.Hour)
	_, err = svc.SetSchedule(ctx, "articles", r2.ID, ptrTime(p2), ptrTime(e2), 0)
	if err != nil {
		t.Fatal(err)
	}
	n, err = svc.ApplyDueSchedules(ctx, p2.Add(time.Second), 10)
	if err != nil || n != 1 {
		t.Fatalf("T1 publish = (%d, %v)", n, err)
	}
	mid, err := svc.Get(ctx, "articles", r2.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if !mid.Published || mid.Live["title"] != "Two phase" {
		t.Fatalf("T1 should publish pinned draft: %+v", mid)
	}
	if mid.Schedule == nil || mid.Schedule.ExpireAt == nil || mid.Schedule.PublishAt != nil {
		t.Fatalf("future expire_at was not preserved after publish: %+v", mid.Schedule)
	}
	n, err = svc.ApplyDueSchedules(ctx, e2.Add(time.Second), 10)
	if err != nil || n != 1 {
		t.Fatalf("T2 expiry = (%d, %v)", n, err)
	}
	end, err := svc.Get(ctx, "articles", r2.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if end.Published || end.Live != nil || end.Schedule.PublishAt != nil || end.Schedule.ExpireAt != nil {
		t.Fatalf("T2 expiry did not unpublish and clear deadlines: %+v", end)
	}
	seenUnpub := false
	for _, ev := range notifier.snapshot() {
		if ev.ID == r2.ID && ev.Event == content.ChangeUnpublished {
			seenUnpub = true
		}
	}
	if !seenUnpub {
		t.Fatal("expiry did not emit record.unpublished webhook")
	}
}

func TestSchedule_VersionConflictCancelAndManualActionsCancelDeadlines(t *testing.T) {
	svc, _, _, _ := newScheduleService(t, false)
	ctx := context.Background()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Sched"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(time.Hour)
	s1, err := svc.SetSchedule(ctx, "articles", rec.ID, ptrTime(due), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Stale expectedVersion (0 for an existing schedule, or older version) is refused with ErrScheduleVersionMismatch.
	_, err = svc.SetSchedule(ctx, "articles", rec.ID, ptrTime(due.Add(time.Hour)), nil, 0)
	if !errors.Is(err, content.ErrScheduleVersionMismatch) {
		t.Fatalf("stale reschedule error = %v, want ErrScheduleVersionMismatch", err)
	}
	_, err = svc.CancelSchedule(ctx, "articles", rec.ID, 999999)
	if !errors.Is(err, content.ErrScheduleVersionMismatch) {
		t.Fatalf("stale cancel error = %v, want ErrScheduleVersionMismatch", err)
	}
	// Proper reschedule bumps version.
	s2, err := svc.SetSchedule(ctx, "articles", rec.ID, ptrTime(due.Add(time.Hour)), nil, s1.Schedule.Version)
	if err != nil || s2.Schedule.Version <= s1.Schedule.Version {
		t.Fatalf("reschedule version = %+v err=%v", s2.Schedule, err)
	}
	_, err = svc.CancelSchedule(ctx, "articles", rec.ID, s2.Schedule.Version)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	cleared, err := svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Schedule != nil && (cleared.Schedule.PublishAt != nil || cleared.Schedule.ExpireAt != nil) {
		t.Fatalf("cancel left deadlines: %+v", cleared.Schedule)
	}
	n, err := svc.ApplyDueSchedules(ctx, due.Add(3*time.Hour), 10)
	if err != nil || n != 0 {
		t.Fatalf("cancelled schedule executed: (%d, %v)", n, err)
	}

	// Manual Publish cancels pending deadlines.
	d2 := time.Now().UTC().Add(time.Hour)
	r2, err := svc.Create(ctx, "articles", map[string]any{"title": "Manual publish"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetSchedule(ctx, "articles", r2.ID, ptrTime(d2), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	mp, err := svc.Publish(ctx, "articles", r2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if mp.Schedule != nil && (mp.Schedule.PublishAt != nil || mp.Schedule.ExpireAt != nil) {
		t.Fatalf("manual Publish did not cancel deadlines: %+v", mp.Schedule)
	}

	// Manual Unpublish cancels pending deadlines.
	_, _ = svc.Update(ctx, "articles", r2.ID, map[string]any{"title": "Updated"})
	up, err := svc.Unpublish(ctx, "articles", r2.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = up
	_, err = svc.SetSchedule(ctx, "articles", r2.ID, nil, ptrTime(time.Now().UTC().Add(time.Hour)), -1)
	if err != nil {
		t.Fatalf("schedule expire-only: %v", err)
	}
	up2, err := svc.Unpublish(ctx, "articles", r2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if up2.Schedule != nil && up2.Schedule.ExpireAt != nil {
		t.Fatalf("manual Unpublish did not cancel expire_at: %+v", up2.Schedule)
	}
}

func TestSchedule_ApprovalRulesAtSchedulingAndExecutionAndFailureRecording(t *testing.T) {
	svc, repo, _, _ := newScheduleService(t, true)
	ctx := context.Background()
	ada := content.WithActor(ctx, "ada")
	bob := content.WithActor(ctx, "bob")
	cyd := content.WithActor(ctx, "cyd")
	due := time.Now().UTC().Add(time.Minute)

	rec, err := svc.Create(ada, "articles", map[string]any{"title": "Draft needs review"})
	if err != nil {
		t.Fatal(err)
	}
	// Unapproved draft cannot be scheduled for publication on approval workflows.
	_, err = svc.SetSchedule(ada, "articles", rec.ID, ptrTime(due), nil, 0)
	if !errors.Is(err, content.ErrNotApproved) {
		t.Fatalf("scheduling unapproved draft error = %v, want ErrNotApproved", err)
	}
	// Expiry-only scheduling is allowed without approval (it only unpublishes).
	_, err = svc.SetSchedule(ada, "articles", rec.ID, nil, ptrTime(due.Add(time.Hour)), 0)
	if err != nil {
		t.Fatalf("expiry-only scheduling on approval type refused: %v", err)
	}
	afterExp, err := svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CancelSchedule(ada, "articles", rec.ID, afterExp.Schedule.Version)
	if err != nil {
		t.Fatalf("cancel after expiry-only: %v", err)
	}

	// Approve via ADR 0067 flow and schedule.
	_, err = svc.RequestReview(bob, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Decide(cyd, "articles", rec.ID, true, "")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := svc.SetSchedule(ada, "articles", rec.ID, ptrTime(due), nil, -1)
	if err != nil {
		t.Fatalf("scheduling approved draft: %v", err)
	}

	// Invalidate approval (review now points to a rejected decision for another digest).
	cur, err := repo.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	cur.Review = &content.Review{State: content.ReviewRejected, Digest: "stale-or-other-digest", At: time.Now().UTC()}
	err = repo.Update(ctx, cur)
	if err != nil {
		t.Fatal(err)
	}

	n, err := svc.ApplyDueSchedules(ctx, due.Add(time.Second), 10)
	if err != nil || n != 0 {
		t.Fatalf("invalidated approval must not apply: (%d, %v)", n, err)
	}
	got, err := svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Published || got.Live != nil {
		t.Fatalf("unapproved pinned revision was published: %+v", got)
	}
	if got.Schedule == nil || got.Schedule.Failure == "" {
		t.Fatalf("approval refusal was not recorded for editor review: %+v", got.Schedule)
	}
	_ = sched
}

func TestSchedule_DoubleWorkerExecutionAppliesOnceAndTransientErrorRetries(t *testing.T) {
	svc, repo, spy, notifier := newScheduleService(t, false)
	ctx := context.Background()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Once"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(-time.Minute)
	_, err = svc.SetSchedule(ctx, "articles", rec.ID, ptrTime(due), nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Two independent Service instances sharing the repository run concurrently.
	model := basicArticlesModel(t)
	svc2 := content.NewService(model, repo)
	spy2 := &spyDeltaPublisher{}
	notifier2 := &spyNotifier{}
	svc2.SetPublisher(spy2)
	svc2.SetChangeNotifier(notifier2)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, s := range []*content.Service{svc, svc2} {
		wg.Add(1)
		go func(s *content.Service) {
			defer wg.Done()
			<-start
			_, _ = s.ApplyDueSchedules(ctx, due.Add(time.Second), 10)
		}(s)
	}
	close(start)
	wg.Wait()

	events := 0
	for _, n := range []*spyNotifier{notifier, notifier2} {
		for _, ev := range n.snapshot() {
			if ev.Event == content.ChangePublished {
				events++
			}
		}
	}
	if events != 1 {
		t.Fatalf("double worker execution emitted %d published webhooks, want 1", events)
	}
	totalPuts := 0
	spy.mu.Lock()
	for _, b := range spy.batches {
		totalPuts += len(b.changes)
	}
	spy.mu.Unlock()
	spy2.mu.Lock()
	for _, b := range spy2.batches {
		totalPuts += len(b.changes)
	}
	spy2.mu.Unlock()
	if totalPuts != 1 {
		t.Fatalf("double worker execution wrote %d delta batches entries, want 1", totalPuts)
	}
}

func basicArticlesModel(t *testing.T) *schema.Model {
	t.Helper()
	m, err := schema.Load([]byte(`
collections:
  articles:
    fields:
      title: {type: text, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

type transientUpdateRepo struct {
	content.Repository
	mu      sync.Mutex
	failOne bool
}

func (r *transientUpdateRepo) Update(ctx context.Context, rec content.Record) error {
	r.mu.Lock()
	if r.failOne {
		r.failOne = false
		r.mu.Unlock()
		return errors.New("temporary storage outage")
	}
	r.mu.Unlock()
	return r.Repository.Update(ctx, rec)
}

func (r *transientUpdateRepo) DueSchedules(ctx context.Context, now time.Time, limit int) ([]content.ScheduleEntry, error) {
	return r.Repository.(content.ScheduleRepository).DueSchedules(ctx, now, limit)
}

func (r *transientUpdateRepo) DropScheduleEntry(ctx context.Context, typ, id string) error {
	return r.Repository.(content.ScheduleRepository).DropScheduleEntry(ctx, typ, id)
}

func (r *transientUpdateRepo) ApplyScheduleOutcome(ctx context.Context, typ, id string, expectedVersion int64, o content.ScheduleOutcome) (content.Record, bool, error) {
	r.mu.Lock()
	if r.failOne {
		r.failOne = false
		r.mu.Unlock()
		return content.Record{}, false, errors.New("temporary storage outage")
	}
	r.mu.Unlock()
	return r.Repository.(content.ScheduleRepository).ApplyScheduleOutcome(ctx, typ, id, expectedVersion, o)
}

func TestSchedule_TransientStorageErrorLeavesDeadlineForRetry(t *testing.T) {
	model := basicArticlesModel(t)
	mem := content.NewMemoryRepository()
	repo := &transientUpdateRepo{Repository: mem}
	svc := content.NewService(model, repo)
	ctx := context.Background()
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Retry me"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().Add(-time.Minute)
	_, err = svc.SetSchedule(ctx, "articles", rec.ID, ptrTime(due), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	repo.mu.Lock()
	repo.failOne = true
	repo.mu.Unlock()

	n, err := svc.ApplyDueSchedules(ctx, time.Now().UTC(), 10)
	if err == nil || n != 0 {
		t.Fatalf("ApplyDueSchedules with transient failure = (%d, %v), want error and 0 applied", n, err)
	}
	stored, err := mem.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Published || stored.Schedule.PublishAt == nil {
		t.Fatalf("transient failure changed state or lost deadline: published=%v schedule=%+v", stored.Published, stored.Schedule)
	}
	entries, err := repo.DueSchedules(ctx, time.Now().UTC(), 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("due index lost entry after transient error: (%+v, %v)", entries, err)
	}

	n, err = svc.ApplyDueSchedules(ctx, time.Now().UTC(), 10)
	if err != nil || n != 1 {
		t.Fatalf("retry run = (%d, %v), want 1 applied", n, err)
	}
	after, err := mem.Get(ctx, "articles", rec.ID)
	if err != nil || !after.Published {
		t.Fatalf("retry did not publish the record: %+v err=%v", after, err)
	}
}
