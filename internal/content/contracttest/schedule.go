package contracttest

import (
	"context"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// RunScheduleIndex checks the atomic due-work schedule index and Schedule persistence of ADR 0073.
func RunScheduleIndex(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()
	t0 := time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)

	t.Run("ScheduleIndex_WrittenInSameWriteQueriedWithoutScanAndRemoved", func(t *testing.T) {
		repo := newRepo(t)
		srepo, ok := repo.(content.ScheduleRepository)
		if !ok {
			t.Fatalf("repository %T does not implement ScheduleRepository", repo)
		}
		pubAt := t0.Add(time.Hour)
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "sched"}})
		if err != nil {
			t.Fatal(err)
		}
		rec.Schedule = &content.Schedule{PublishAt: &pubAt, PinnedSeq: 1, Version: 10}
		err = repo.Update(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil || got.Schedule == nil || got.Schedule.Version != 10 || got.Schedule.PinnedSeq != 1 || got.Schedule.PublishAt == nil || !got.Schedule.PublishAt.Equal(pubAt) {
			t.Fatalf("stored Schedule lost fields: %+v err=%v", got.Schedule, err)
		}
		revs, err := repo.Revisions(ctx, "articles", rec.ID)
		if err != nil || len(revs) < 2 {
			t.Fatalf("Revisions: %v", err)
		}
		lastRev := revs[len(revs)-1]
		if lastRev.Schedule == nil || lastRev.Schedule.Version != 10 {
			t.Fatalf("revision snapshot missing schedule: %+v", lastRev.Schedule)
		}

		// Not due before deadline.
		entries, err := srepo.DueSchedules(ctx, pubAt.Add(-time.Minute), 10)
		if err != nil || len(entries) != 0 {
			t.Fatalf("early DueSchedules = (%+v, %v), want empty", entries, err)
		}
		// Due at exact deadline.
		entries, err = srepo.DueSchedules(ctx, pubAt, 10)
		if err != nil || len(entries) != 1 || entries[0].ID != rec.ID || entries[0].Version != 10 || entries[0].Type != "articles" {
			t.Fatalf("due entries = (%+v, %v)", entries, err)
		}

		// Reschedule to a later time removes the old index position (no duplicate rows).
		later := t0.Add(5 * time.Hour)
		rec.Schedule = &content.Schedule{PublishAt: &later, PinnedSeq: 2, Version: 20}
		err = repo.Update(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		entries, err = srepo.DueSchedules(ctx, pubAt.Add(2*time.Hour), 10)
		if err != nil || len(entries) != 0 {
			t.Fatalf("rescheduled entry still due at old time: (%+v, %v)", entries, err)
		}
		entries, err = srepo.DueSchedules(ctx, later, 10)
		if err != nil || len(entries) != 1 || entries[0].Version != 20 || entries[0].PinnedSeq != 2 {
			t.Fatalf("rescheduled entries = (%+v, %v)", entries, err)
		}

		// Clearing deadlines removes the index entry.
		rec.Schedule.PublishAt = nil
		rec.Schedule.Version = 30
		err = repo.Update(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		entries, err = srepo.DueSchedules(ctx, later.Add(time.Hour), 10)
		if err != nil || len(entries) != 0 {
			t.Fatalf("cleared schedule still in due index: (%+v, %v)", entries, err)
		}

		// Delete removes an existing index entry.
		expAt := t0.Add(time.Minute)
		rec.Schedule = &content.Schedule{ExpireAt: &expAt, PinnedSeq: 3, Version: 40}
		err = repo.Update(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		err = repo.Delete(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		entries, err = srepo.DueSchedules(ctx, expAt.Add(time.Hour), 10)
		if err != nil || len(entries) != 0 {
			t.Fatalf("deleted record left due index entry: (%+v, %v)", entries, err)
		}
	})
}

// RunScheduleOutcomeCAS checks the conditional repository transition on all backends.
func RunScheduleOutcomeCAS(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()
	repo := newRepo(t)
	srepo, ok := repo.(content.ScheduleRepository)
	if !ok {
		t.Fatalf("repository %T lacks ScheduleRepository", repo)
	}
	pubAt := time.Now().UTC().Add(time.Hour)
	rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "draft-1"}})
	if err != nil {
		t.Fatal(err)
	}
	rec.Schedule = &content.Schedule{PublishAt: &pubAt, PinnedSeq: 1, Version: 5}
	err = repo.Update(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	// Move draft forward while keeping the same schedule_version=5.
	err = repo.Update(ctx, content.Record{Type: "articles", ID: rec.ID, Data: map[string]any{"title": "draft-2"}, Schedule: rec.Schedule})
	if err != nil {
		t.Fatal(err)
	}
	cur, err := repo.Get(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cur.Data["title"] != "draft-2" {
		t.Fatalf("draft update missing: %+v", cur.Data)
	}

	pinData := map[string]any{"title": "pinned-title"}
	outcome := content.ScheduleOutcome{
		Kind: content.SchedulePublish, Data: pinData, At: time.Now().UTC(),
		NextSchedule: content.Schedule{PublishAt: nil, Version: 6, PinnedSeq: 1},
	}
	appliedRec, applied, err := srepo.ApplyScheduleOutcome(ctx, "articles", rec.ID, 5, outcome)
	if err != nil || !applied {
		t.Fatalf("first ApplyScheduleOutcome = (applied=%v, err=%v), want applied", applied, err)
	}
	if appliedRec.Live["title"] != "pinned-title" || appliedRec.Schedule.Version != 6 || appliedRec.Schedule.PublishAt != nil {
		t.Fatalf("outcome record = %+v", appliedRec)
	}
	// Second worker with old expectedVersion=5 must be rejected without changes.
	_, applied2, err2 := srepo.ApplyScheduleOutcome(ctx, "articles", rec.ID, 5, outcome)
	if err2 != nil || applied2 {
		t.Fatalf("second ApplyScheduleOutcome applied twice: (%v, %v)", applied2, err2)
	}
	// Due index cleared after apply.
	if entries, derr := srepo.DueSchedules(ctx, pubAt.Add(time.Hour), 10); derr != nil || len(entries) != 0 {
		t.Fatalf("applied schedule still in due index: (%+v, %v)", entries, derr)
	}
}
