package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// A crop is a rectangle as fractions of the image: all four values or none, inside the image, and
// not empty (ADR 0028).
func TestMedia_CropIsAWholeRectangleInsideTheImage(t *testing.T) {
	m, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n"))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(m, content.NewMemoryRepository())
	ctx := context.Background()
	with := func(extra map[string]any) map[string]any {
		data := map[string]any{"title": "Logo", "filename": "l.png", "mime": "image/png"}
		for k, v := range extra {
			data[k] = v
		}
		return data
	}
	accepted := map[string]map[string]any{
		"no crop":     with(nil),
		"inner crop":  with(map[string]any{"crop_x": 0.1, "crop_y": 0.1, "crop_w": 0.5, "crop_h": 0.5}),
		"whole image": with(map[string]any{"crop_x": 0.0, "crop_y": 0.0, "crop_w": 1.0, "crop_h": 1.0}),
	}
	refused := map[string]map[string]any{
		"only one axis":   with(map[string]any{"crop_x": 0.1}),
		"three of four":   with(map[string]any{"crop_x": 0.1, "crop_y": 0.1, "crop_w": 0.5}),
		"past the right":  with(map[string]any{"crop_x": 0.8, "crop_y": 0.0, "crop_w": 0.5, "crop_h": 1.0}),
		"empty width":     with(map[string]any{"crop_x": 0.1, "crop_y": 0.1, "crop_w": 0.0, "crop_h": 0.5}),
		"negative origin": with(map[string]any{"crop_x": -0.1, "crop_y": 0.0, "crop_w": 0.5, "crop_h": 0.5}),
	}
	for name, data := range accepted {
		if _, err := svc.CreateMedia(ctx, "u1", data); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
	}
	for name, data := range refused {
		var verr *content.ValidationError
		if _, err := svc.CreateMedia(ctx, "u1", data); !errors.As(err, &verr) {
			t.Errorf("%s accepted (err %v)", name, err)
		}
	}
}
