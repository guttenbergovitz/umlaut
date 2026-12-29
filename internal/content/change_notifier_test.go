package content_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

type spyNotifier struct {
	mu     sync.Mutex
	events []content.PublicChange
	err    error
	onCall func()
}

func (n *spyNotifier) NotifyPublicChange(_ context.Context, ev content.PublicChange) error {
	if n.onCall != nil {
		n.onCall()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
	return n.err
}

func (n *spyNotifier) snapshot() []content.PublicChange {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]content.PublicChange(nil), n.events...)
}

func newNotifyService(t *testing.T) (*content.Service, *spyNotifier) {
	t.Helper()
	svc, _, _ := newDeltaService(t)
	notifier := &spyNotifier{}
	svc.SetChangeNotifier(notifier)
	return svc, notifier
}

func TestChangeNotifier_OnlyPublicTransitionsEmitExpectedEvents(t *testing.T) {
	svc, notifier := newNotifyService(t)

	draft, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(t.Context(), "articles", draft.ID, map[string]any{"title": "Draft edited"}); err != nil {
		t.Fatal(err)
	}
	// Unpublishing an unpublished draft is not a public transition.
	if _, err = svc.Unpublish(t.Context(), "articles", draft.ID); err != nil {
		t.Fatal(err)
	}
	if got := notifier.snapshot(); len(got) != 0 {
		t.Fatalf("draft-only operations emitted events: %+v", got)
	}

	pub, err := svc.Publish(t.Context(), "articles", draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Republish is also a public change signal.
	if _, err = svc.Publish(t.Context(), "articles", draft.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Unpublish(t.Context(), "articles", draft.ID); err != nil {
		t.Fatal(err)
	}

	trashed, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Trash me"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "articles", trashed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Trash(t.Context(), "articles", trashed.ID); err != nil {
		t.Fatal(err)
	}
	// Trashing an unpublished draft does not emit a removal event.
	draftTrash, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Draft trash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Trash(t.Context(), "articles", draftTrash.ID); err != nil {
		t.Fatal(err)
	}

	deletedPub, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Delete pub"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(t.Context(), "articles", deletedPub.ID); err != nil {
		t.Fatal(err)
	}
	if err = svc.Delete(t.Context(), "articles", deletedPub.ID); err != nil {
		t.Fatal(err)
	}

	deletedDraft, err := svc.Create(t.Context(), "articles", map[string]any{"title": "Delete draft"})
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Delete(t.Context(), "articles", deletedDraft.ID); err != nil {
		t.Fatal(err)
	}

	events := notifier.snapshot()
	wantOrder := []struct {
		event  string
		id     string
		reason string
	}{
		{content.ChangePublished, draft.ID, ""},
		{content.ChangePublished, draft.ID, ""},
		{content.ChangeUnpublished, draft.ID, ""},
		{content.ChangePublished, trashed.ID, ""},
		{content.ChangeRemoved, trashed.ID, "trashed"},
		{content.ChangePublished, deletedPub.ID, ""},
		{content.ChangeRemoved, deletedPub.ID, "deleted"},
	}
	if len(events) != len(wantOrder) {
		t.Fatalf("got %d events (%+v), want %d", len(events), events, len(wantOrder))
	}
	seenVersions := map[string]bool{}
	for i, w := range wantOrder {
		got := events[i]
		if got.Event != w.event || got.ID != w.id || got.Type != "articles" || got.Reason != w.reason {
			t.Errorf("event[%d] = %+v, want %+v", i, got, w)
		}
		if got.Version == "" || got.At.IsZero() {
			t.Errorf("event[%d] missing version or timestamp: %+v", i, got)
		}
		if seenVersions[got.Version] {
			t.Errorf("duplicate public version marker %s", got.Version)
		}
		seenVersions[got.Version] = true
	}
	if pub.ID != draft.ID {
		t.Fatal("unexpected publish result")
	}
}

func TestChangeNotifier_ErrorNeverFailsCommittedWriteAndRunsOutsideLock(t *testing.T) {
	svc, notifier := newNotifyService(t)
	rec, err := svc.Create(t.Context(), "articles", map[string]any{"title": "One"})
	if err != nil {
		t.Fatal(err)
	}
	notifier.err = errors.New("SQS unavailable")

	done := make(chan struct{})
	notifier.onCall = func() {
		// Creating another record would deadlock if NotifyPublicChange ran under the write lock.
		_, createErr := svc.Create(t.Context(), "articles", map[string]any{"title": "Concurrent"})
		if createErr == nil {
			close(done)
		}
	}

	type res struct {
		rec content.Record
		err error
	}
	ch := make(chan res, 1)
	go func() {
		p, err := svc.Publish(t.Context(), "articles", rec.ID)
		ch <- res{p, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil || !r.rec.Published {
			t.Fatalf("Publish failed despite notifier error: (%+v, %v)", r.rec, r.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked in ChangeNotifier")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ChangeNotifier was called while holding the content write lock")
	}
}
