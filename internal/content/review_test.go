package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// ADR 0067: a type that asks for approval publishes only the content someone else approved.
func TestReview_PublishNeedsSomeoneElsesApprovalOfThisContent(t *testing.T) {
	model, err := schema.Load([]byte("collections:\n  news:\n    workflow: approval\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	ctx := context.Background()
	ada, bob, cyd := content.WithActor(ctx, "ada"), content.WithActor(ctx, "bob"), content.WithActor(ctx, "cyd")
	rec, err := svc.Create(ada, "news", map[string]any{"title": "a"})
	if err != nil {
		t.Fatal(err)
	}
	state := func() content.ReviewState {
		t.Helper()
		got, gerr := svc.Get(ctx, "news", rec.ID, false)
		if gerr != nil {
			t.Fatal(gerr)
		}
		return got.ReviewState()
	}
	refused := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	_, err = svc.Publish(ada, "news", rec.ID)
	refused("publish a draft", err, content.ErrNotApproved)
	_, err = svc.Decide(bob, "news", rec.ID, true, "")
	refused("approve what nobody asked about", err, content.ErrNoReview)

	// Bob asks about Ada's text: neither of them may approve it.
	if _, err = svc.RequestReview(bob, "news", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.RequestReview(cyd, "news", rec.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Decide(ada, "news", rec.ID, true, "")
	refused("the author approves", err, content.ErrOwnWork)
	_, err = svc.Decide(bob, "news", rec.ID, true, "")
	refused("who asked first approves", err, content.ErrOwnWork)
	_, err = svc.Decide(cyd, "news", rec.ID, true, "")
	refused("who asked again approves", err, content.ErrOwnWork)
	_, err = svc.Decide(content.WithActor(ctx, "dan"), "news", rec.ID, false, " ")
	refused("reject without a note", err, content.ErrNoteNeeded)
	if _, err = svc.Decide(content.WithActor(ctx, "dan"), "news", rec.ID, false, "typo"); err != nil || state() != content.ReviewRejected {
		t.Fatalf("reject: %v, %q", err, state())
	}
	_, err = svc.Publish(ada, "news", rec.ID)
	refused("publish a rejected draft", err, content.ErrNotApproved)

	if _, err = svc.RequestReview(ada, "news", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Decide(content.WithActor(ctx, "dan"), "news", rec.ID, true, ""); err != nil || state() != content.ReviewApproved {
		t.Fatalf("approve: %v, %q", err, state())
	}
	// A change makes the record a draft again; the approved text put back is approved again.
	if _, err = svc.Update(ada, "news", rec.ID, map[string]any{"title": "b"}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Publish(ada, "news", rec.ID)
	refused("publish a changed draft", err, content.ErrNotApproved)
	if state() != "" {
		t.Errorf("changed draft = %q", state())
	}
	if _, err = svc.Update(ada, "news", rec.ID, map[string]any{"title": "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ada, "news", rec.ID); err != nil {
		t.Fatalf("publish the approved text: %v", err)
	}
}
