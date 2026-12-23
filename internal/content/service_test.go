package content

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func newService(t *testing.T) *Service {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(model, NewMemoryRepository())
}

func TestCreate_StoresAValidRecordAsDraft(t *testing.T) {
	svc := newService(t)
	rec, err := svc.Create(context.Background(), "articles", map[string]any{"title": "Hello"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if rec.ID == "" {
		t.Fatal("Create returned a record without an ID")
	}
	if rec.Published {
		t.Fatal("a new record is published; it must start as a draft")
	}
}

func TestCreate_RejectsAnInvalidRecord(t *testing.T) {
	svc := newService(t)
	_, err := svc.Create(context.Background(), "articles", map[string]any{})
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("Create(missing title) error = %v, want a *ValidationError", err)
	}
}

func TestCreate_RejectsAFieldNotInTheModel(t *testing.T) {
	svc := newService(t)
	_, err := svc.Create(context.Background(), "articles", map[string]any{"title": "Hi", "colour": "red"})
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("Create(unknown field) error = %v, want a *ValidationError", err)
	}
}

func TestCreate_RejectsAnUnknownType(t *testing.T) {
	svc := newService(t)
	_, err := svc.Create(context.Background(), "pages", map[string]any{"title": "Hi"})
	if !errors.Is(err, ErrUnknownType) {
		t.Fatalf("Create(unknown type) error = %v, want ErrUnknownType", err)
	}
}

func TestGet_HidesDraftsFromThePublicView(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "Draft"})
	_, err := svc.Get(ctx, "articles", rec.ID, true)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("public Get(draft) error = %v, want ErrNotFound", err)
	}
	if _, err := svc.Get(ctx, "articles", rec.ID, false); err != nil {
		t.Fatalf("admin Get(draft) error = %v, want the record", err)
	}
}

func TestPublish_MakesTheRecordPublic(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "Live soon"})
	if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	got, err := svc.Get(ctx, "articles", rec.ID, true)
	if err != nil {
		t.Fatalf("public Get after Publish error = %v", err)
	}
	if !got.Published {
		t.Fatal("record is not published after Publish")
	}
}

func TestPublish_UnknownRecordIsNotFound(t *testing.T) {
	svc := newService(t)
	_, err := svc.Publish(context.Background(), "articles", "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Publish(missing) error = %v, want ErrNotFound", err)
	}
}

func TestList_PublicViewOnlyShowsPublishedRecords(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	live, _ := svc.Create(ctx, "articles", map[string]any{"title": "Live"})
	if _, err := svc.Create(ctx, "articles", map[string]any{"title": "Draft"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "articles", live.ID); err != nil {
		t.Fatal(err)
	}

	public, err := svc.ListPage(ctx, "articles", true, ListQuery{Pattern: "all", Limit: 100})
	if err != nil {
		t.Fatalf("public ListPage error = %v", err)
	}
	if len(public.Items) != 1 || public.Items[0].ID != live.ID {
		t.Fatalf("public ListPage = %v, want only the published record", public.Items)
	}
	all, err := svc.ListPage(ctx, "articles", false, ListQuery{Pattern: "all", Limit: 100})
	if err != nil {
		t.Fatalf("admin ListPage error = %v", err)
	}
	if len(all.Items) != 2 {
		t.Fatalf("admin ListPage has %d records, want 2", len(all.Items))
	}
}

func TestGet_ReturnsACopyOfTheData(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	rec, _ := svc.Create(ctx, "articles", map[string]any{"title": "Original"})
	got, _ := svc.Get(ctx, "articles", rec.ID, false)
	got.Data["title"] = "Changed by caller"
	again, _ := svc.Get(ctx, "articles", rec.ID, false)
	if again.Data["title"] != "Original" {
		t.Fatalf("store changed after the caller edited a returned map: %v", again.Data["title"])
	}
}

func TestService_CreatesAreSafeFromConcurrentGoroutines(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	const n = 50
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Create(ctx, "articles", map[string]any{"title": "Parallel"}); err != nil {
				t.Errorf("Create in goroutine: %v", err)
			}
		}()
	}
	wg.Wait()
	all, err := svc.ListPage(ctx, "articles", false, ListQuery{Pattern: "all", Limit: 100})
	if err != nil {
		t.Fatalf("ListPage error = %v", err)
	}
	if len(all.Items) != n {
		t.Fatalf("ListPage after %d concurrent creates has %d records", n, len(all.Items))
	}
}
