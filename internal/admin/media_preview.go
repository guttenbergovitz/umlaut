package admin

import (
	"fmt"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media"
)

// mediaPreviewView is the preview section of a saved media record (ADR 0029). The percentages place
// the focal marker and the crop rectangle over the image; the admin script keeps them in step with the
// form's fields.
type mediaPreviewView struct {
	ImgSrc     string
	Alt        string
	Image      bool
	FocalStyle string
	HasCrop    bool
	CropStyle  string
	Filename   string
	Type       string
	Size       string
	Dimensions string
	PublicPath string
}

// mediaPreviewOf builds the preview of a record. Focal point and crop default to the centre and the
// whole image when unset.
func mediaPreviewOf(id string, data map[string]any, published bool) mediaPreviewView {
	mime, _ := data["mime"].(string)
	p := mediaPreviewView{
		ImgSrc:   "/admin/media/" + id + "/original",
		Alt:      stringOf(data["alt"]),
		Image:    isImage(mime),
		Filename: stringOf(data["filename"]),
		Type:     mime,
	}
	fx, fy := numberOr(data["focal_x"], 0.5), numberOr(data["focal_y"], 0.5)
	p.FocalStyle = fmt.Sprintf("left:%.1f%%;top:%.1f%%", fx*100, fy*100)
	cx, okx := numberValue(data["crop_x"])
	cy, oky := numberValue(data["crop_y"])
	cw, okw := numberValue(data["crop_w"])
	ch, okh := numberValue(data["crop_h"])
	if okx && oky && okw && okh && cw >= 0.01 && ch >= 0.01 {
		p.HasCrop = true
		p.CropStyle = fmt.Sprintf("left:%.2f%%;top:%.2f%%;width:%.2f%%;height:%.2f%%", cx*100, cy*100, cw*100, ch*100)
	}
	if b, ok := numberValue(data["bytes"]); ok {
		p.Size = humanBytes(int64(b))
	}
	if w, okw := numberValue(data["width"]); okw {
		if h, okh := numberValue(data["height"]); okh {
			p.Dimensions = fmt.Sprintf("%d × %d px", int64(w), int64(h))
		}
	}
	if published {
		p.PublicPath = media.PublicPath(id, mime)
	}
	return p
}

func isImage(mime string) bool {
	return len(mime) > len("image/") && mime[:len("image/")] == "image/"
}

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

func numberValue(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func numberOr(v any, def float64) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return def
}

// previewOf attaches the preview to a saved media record's editor.
func previewOf(rec content.Record) mediaPreviewView {
	return mediaPreviewOf(rec.ID, rec.Data, rec.Published)
}
