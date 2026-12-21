package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func slugService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  articles:
    fields:
      title: {type: text}
      slug: {type: slug}
  pages:
    fields:
      slug: {type: slug}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestSlug_FormatIsLowercaseWordsWithHyphens(t *testing.T) {
	ctx := context.Background()
	svc := slugService(t)
	var verr *content.ValidationError
	for _, bad := range []string{"Hello", "a b", "-lead", "trail-", "a--b", "ünï"} {
		if _, err := svc.Create(ctx, "articles", map[string]any{"slug": bad}); !errors.As(err, &verr) {
			t.Errorf("slug %q = %v, want ValidationError", bad, err)
		}
	}
	if _, err := svc.Create(ctx, "articles", map[string]any{"slug": "hello-world-2"}); err != nil {
		t.Fatalf("valid slug = %v", err)
	}
}

func TestSlug_UniqueWithinAType(t *testing.T) {
	ctx := context.Background()
	svc := slugService(t)
	first, err := svc.Create(ctx, "articles", map[string]any{"slug": "about"})
	if err != nil {
		t.Fatal(err)
	}
	var verr *content.ValidationError
	if _, err := svc.Create(ctx, "articles", map[string]any{"slug": "about"}); !errors.As(err, &verr) {
		t.Fatalf("duplicate slug = %v, want ValidationError", err)
	}
	if _, err := svc.Create(ctx, "pages", map[string]any{"slug": "about"}); err != nil {
		t.Fatalf("same slug in another type = %v, want nil", err)
	}
	if _, err := svc.Update(ctx, "articles", first.ID, map[string]any{"slug": "about"}); err != nil {
		t.Fatalf("keeping own slug on update = %v", err)
	}
	other, _ := svc.Create(ctx, "articles", map[string]any{"slug": "team"})
	if _, err := svc.Update(ctx, "articles", other.ID, map[string]any{"slug": "about"}); !errors.As(err, &verr) {
		t.Fatalf("update onto a taken slug = %v, want ValidationError", err)
	}
}
