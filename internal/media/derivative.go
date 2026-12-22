package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Option configures the media service.
type Option func(*Service)

// WithDeriver turns on derivative URLs, /media/{id}/{preset}.{ext} (ADR 0027). Without it they answer 404.
func WithDeriver(d *derive.Deriver) Option {
	return func(s *Service) { s.deriver = d }
}

// Purge removes what a deleted media record leaves behind: its cached derivatives and its original
// file, under any extension the uploads store (umlaut-4vp). The admin panel calls it after the record
// is deleted, so the file is found by the record's ID alone.
func (s *Service) Purge(id string) error {
	if s.deriver != nil {
		if err := s.deriver.Purge(id); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, ext := range storedExt {
		if seen[ext] {
			continue
		}
		seen[ext] = true
		if err := s.store.Delete(id + "." + ext); err != nil {
			return err
		}
	}
	return nil
}

// derivativeFormats are the extensions a derivative URL may name (ADR 0027). AVIF is not served.
var derivativeFormats = map[string]string{"webp": "image/webp", "jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png"}

// originalExt is the extension an original is stored under, by its recognised type. Only rasters
// have derivatives.
var originalExt = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/gif": "gif", "image/webp": "webp"}

// serveDerivative answers /media/{id}/{preset}.{ext} for a published raster. The variant is built by
// the deriver, which caches it on disk; the response carries an ETag so a repeat request can get 304.
func (s *Service) serveDerivative(w http.ResponseWriter, r *http.Request, id, preset, format string, a access) {
	mimeOut, ok := derivativeFormats[format]
	if s.deriver == nil || !ok {
		http.NotFound(w, r)
		return
	}
	rec, err := s.content.Get(r.Context(), schema.MediaType, id, a.publicOnly)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	mime, _ := rec.Data["mime"].(string)
	ext, raster := originalExt[mime]
	if !raster {
		http.NotFound(w, r)
		return
	}
	name := rec.ID + "." + ext
	src, err := s.store.Get(name)
	if err != nil {
		http.Error(w, "original is missing", http.StatusInternalServerError)
		return
	}
	variant, err := s.deriver.Variant(r.Context(), derive.Request{
		MediaID: rec.ID,
		Version: name,
		Source:  src,
		Preset:  preset,
		Format:  format,
		Focal:   focalOf(rec),
		Crop:    cropOf(rec),
	})
	switch {
	case errors.Is(err, derive.ErrUnknownPreset), errors.Is(err, derive.ErrUnknownFormat), errors.Is(err, gorklet.ErrUnsupportedMedia):
		http.NotFound(w, r)
		return
	case errors.Is(err, derive.ErrBusy):
		w.Header().Set("Retry-After", "1")
		http.Error(w, "transforms are busy", http.StatusServiceUnavailable)
		return
	case err != nil:
		slog.ErrorContext(r.Context(), "derivative failed", "media", rec.ID, "preset", preset, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(variant)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", a.cache)
	h.Set("Content-Type", mimeOut)
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(variant)
}

// cropOf is the record's crop rectangle, or nil when no crop is set. Content validation makes the four
// values all-or-none, so a partial crop is treated as no crop.
func cropOf(rec content.Record) *derive.Rect {
	x, okx := numberOf(rec.Data["crop_x"])
	y, oky := numberOf(rec.Data["crop_y"])
	w, okw := numberOf(rec.Data["crop_w"])
	h, okh := numberOf(rec.Data["crop_h"])
	if !okx || !oky || !okw || !okh {
		return nil
	}
	return &derive.Rect{X: x, Y: y, W: w, H: h}
}

func numberOf(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

// focalOf is the record's focal point as the anchor the deriver expects, or empty when unset.
func focalOf(rec content.Record) string {
	x, okx := rec.Data["focal_x"].(float64)
	y, oky := rec.Data["focal_y"].(float64)
	if !okx || !oky {
		return ""
	}
	return fmt.Sprintf("fp:%g:%g", x, y)
}
