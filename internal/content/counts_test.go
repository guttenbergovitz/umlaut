package content_test

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func TestCount_MatchesTheListForTheSameFilters(t *testing.T) {
	ctx := context.Background()
	svc := newLifecycleService(t)
	for i := 0; i < 4; i++ {
		owner := "user-a"
		if i%2 == 1 {
			owner = "user-b"
		}
		rec, err := svc.CreateOwned(ctx, "articles", map[string]any{"title": "t", "rating": float64(i), "status": "draft"}, owner)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name       string
		publicOnly bool
		ownedBy    string
	}{
		{"everything", false, ""},
		{"public", true, ""},
		{"own", false, "user-a"},
	}
	for _, c := range cases {
		counts, err := svc.Count(ctx, "articles", c.publicOnly, c.ownedBy)
		if err != nil {
			t.Fatalf("%s: Count error = %v", c.name, err)
		}
		page, err := svc.ListPage(ctx, "articles", c.publicOnly, content.ListQuery{Pattern: "all", OwnedBy: c.ownedBy, Limit: 100})
		if err != nil {
			t.Fatalf("%s: ListPage error = %v", c.name, err)
		}
		if counts.Total != len(page.Items) {
			t.Errorf("%s: Total = %d, list has %d", c.name, counts.Total, len(page.Items))
		}
		published := 0
		for _, rec := range page.Items {
			if rec.Published {
				published++
			}
		}
		if counts.Published != published || counts.Draft != counts.Total-published {
			t.Errorf("%s: counts = %+v, list has %d published of %d", c.name, counts, published, len(page.Items))
		}
	}
}

func TestCount_UnknownTypeIsAnError(t *testing.T) {
	if _, err := newLifecycleService(t).Count(context.Background(), "nope", false, ""); err == nil {
		t.Error("unknown type counted without error")
	}
}
