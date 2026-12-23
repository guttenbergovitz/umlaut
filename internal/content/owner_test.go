package content_test

import (
	"context"
	"os"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func ownerService(t *testing.T) *content.Service {
	t.Helper()
	data, err := os.ReadFile("../../contracts/content-types.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return content.NewService(model, content.NewMemoryRepository())
}

func TestCreateOwned_StampsTheOwnerAndTheListFiltersByIt(t *testing.T) {
	ctx := context.Background()
	svc := ownerService(t)
	a, err := svc.CreateOwned(ctx, "articles", map[string]any{"title": "by a"}, "user-a")
	if err != nil || a.CreatedBy != "user-a" {
		t.Fatalf("CreateOwned = %+v, %v", a, err)
	}
	if _, err = svc.CreateOwned(ctx, "articles", map[string]any{"title": "by b"}, "user-b"); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListPage(ctx, "articles", false, content.ListQuery{Pattern: "all", OwnedBy: "user-a"})
	if err != nil || len(page.Items) != 1 || page.Items[0].CreatedBy != "user-a" {
		t.Fatalf("ListPage owned by a = %+v, %v; want one record", page.Items, err)
	}
}
