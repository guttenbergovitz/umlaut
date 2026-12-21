package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func topicService(t *testing.T) *content.Service {
	t.Helper()
	model, err := schema.Load([]byte(`collections:
  topics:
    taxonomy: true
    hierarchical: true
    fields:
      name: {type: text, required: true}
      parent: {type: relation, to: topics}
`))
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestTaxonomy_ParentChainIsRefusedWhenItWouldLoop(t *testing.T) {
	ctx := context.Background()
	svc := topicService(t)
	root, _ := svc.Create(ctx, "topics", map[string]any{"name": "root"})
	child, err := svc.Create(ctx, "topics", map[string]any{"name": "child", "parent": root.ID})
	if err != nil {
		t.Fatalf("valid parent = %v", err)
	}
	var verr *content.ValidationError
	if _, err := svc.Update(ctx, "topics", root.ID, map[string]any{"name": "root", "parent": child.ID}); !errors.As(err, &verr) {
		t.Fatalf("cycle through two terms = %v, want ValidationError", err)
	}
	if _, err := svc.Update(ctx, "topics", root.ID, map[string]any{"name": "root", "parent": root.ID}); !errors.As(err, &verr) {
		t.Fatalf("self parent = %v, want ValidationError", err)
	}
	got, _ := svc.Get(ctx, "topics", root.ID, false)
	if _, ok := got.Data["parent"]; ok {
		t.Fatalf("refused update changed the record: %v", got.Data)
	}
}
