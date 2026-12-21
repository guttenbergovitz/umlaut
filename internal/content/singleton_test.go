package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func singletonService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  settings:
    singleton: true
    fields:
      title: {type: text}
  articles:
    fields:
      title: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestSingleton_CreateOnceAndReadBack(t *testing.T) {
	ctx := context.Background()
	svc := singletonService(t)
	if _, err := svc.Singleton(ctx, "settings"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("empty singleton = %v, want ErrNotFound", err)
	}
	first, err := svc.Create(ctx, "settings", map[string]any{"title": "Site"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Create(ctx, "settings", map[string]any{"title": "Again"}); !errors.Is(err, content.ErrSingletonExists) {
		t.Fatalf("second create = %v, want ErrSingletonExists", err)
	}
	got, err := svc.Singleton(ctx, "settings")
	if err != nil || got.ID != first.ID {
		t.Fatalf("Singleton = %+v, %v; want the first record", got, err)
	}
}

func TestSingleton_OrdinaryTypesStillHaveMany(t *testing.T) {
	ctx := context.Background()
	svc := singletonService(t)
	for i := 0; i < 2; i++ {
		if _, err := svc.Create(ctx, "articles", map[string]any{"title": "x"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSingleton_OnlySingletonsCanBeAskedFor(t *testing.T) {
	svc := singletonService(t)
	if _, err := svc.Singleton(context.Background(), "articles"); !errors.Is(err, content.ErrNotSingleton) {
		t.Fatalf("Singleton(articles) = %v, want ErrNotSingleton", err)
	}
}
