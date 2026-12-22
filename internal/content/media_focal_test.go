package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// The focal point is a fraction of the image, so each axis must lie within [0, 1] (ADR 0049).
func TestMedia_FocalPointStaysWithinTheImage(t *testing.T) {
	m, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(m, content.NewMemoryRepository())
	ctx := context.Background()
	base := func(x, y float64) map[string]any {
		return map[string]any{"title": "Logo", "filename": "l.png", "mime": "image/png", "focal_x": x, "focal_y": y}
	}
	refused := []map[string]any{base(1.5, 0.5), base(0.5, -0.1)}
	for _, data := range refused {
		var verr *content.ValidationError
		if _, cerr := svc.CreateMedia(ctx, "u1", data); !errors.As(cerr, &verr) {
			t.Errorf("focal %v,%v: err = %v, want a validation error", data["focal_x"], data["focal_y"], cerr)
		}
	}
	for _, edge := range [][2]float64{{0, 0}, {1, 1}, {0.25, 0.75}} {
		if _, cerr := svc.CreateMedia(ctx, "u1", base(edge[0], edge[1])); cerr != nil {
			t.Errorf("focal %v refused: %v", edge, cerr)
		}
	}
	rec, err := svc.CreateMedia(ctx, "u1", base(0.5, 0.5))
	if err != nil {
		t.Fatal(err)
	}
	var verr *content.ValidationError
	if _, err := svc.Update(ctx, schema.MediaType, rec.ID, map[string]any{"title": "Logo", "focal_x": 2.0, "focal_y": 0.5}); !errors.As(err, &verr) {
		t.Errorf("edit to focal 2 = %v, want a validation error", err)
	}
}
