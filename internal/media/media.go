// Package media stores uploaded files and serves their originals (ADR 0049). Media records live in the
// content service's built-in media type; the original files live in a Store. The file's type comes
// from its content, never from its name.
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	// Raster formats the upload recognises: their headers give the dimensions.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/media/derive"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

var (
	// ErrUnsupportedType means the content is not a type the uploads accept (JPEG, PNG, GIF, WebP,
	// AVIF, SVG or PDF).
	ErrUnsupportedType = errors.New("media: file type is not accepted")
	// ErrTooLarge means the file is over the upload limit.
	ErrTooLarge = errors.New("media: file is larger than the upload limit")
)

// Store keeps the original files by name.
type Store interface {
	Put(name string, data []byte) error
	Get(name string) ([]byte, error)
	// Delete removes a file. A file that is not there is not an error.
	Delete(name string) error
}

// DiskStore keeps originals as files in one directory.
type DiskStore struct{ Dir string }

// Delete removes a file, or does nothing when it is absent.
func (s DiskStore) Delete(name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Put writes a file atomically: a temporary file in the same directory, then a rename.
func (s DiskStore) Put(name string, data []byte) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, "original-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, filepath.Join(s.Dir, name))
}

// Get reads a file by name.
func (s DiskStore) Get(name string) ([]byte, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(s.Dir, name))
}

func checkName(name string) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return errors.New("media: file name is not a safe path segment")
	}
	return nil
}

// kind is what an upload was recognised as.
type kind struct {
	mime          string
	ext           string
	width, height int
}

// sniff recognises a file by its content. Raster sizes come from the header; SVG, AVIF and PDF have no
// size here and report zero.
func sniff(data []byte) (kind, error) {
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return kind{mime: "application/pdf", ext: "pdf"}, nil
	case len(data) >= 12 && string(data[4:8]) == "ftyp" && (string(data[8:12]) == "avif" || string(data[8:12]) == "avis"):
		return kind{mime: "image/avif", ext: "avif"}, nil
	case isSVG(data):
		return kind{mime: "image/svg+xml", ext: "svg"}, nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return kind{}, ErrUnsupportedType
	}
	if err := derive.CheckSourcePixels(cfg.Width, cfg.Height); err != nil {
		return kind{}, err
	}
	switch format {
	case "png":
		return kind{"image/png", "png", cfg.Width, cfg.Height}, nil
	case "jpeg":
		return kind{"image/jpeg", "jpg", cfg.Width, cfg.Height}, nil
	case "gif":
		return kind{"image/gif", "gif", cfg.Width, cfg.Height}, nil
	case "webp":
		return kind{"image/webp", "webp", cfg.Width, cfg.Height}, nil
	}
	return kind{}, ErrUnsupportedType
}

func isSVG(data []byte) bool {
	head := data[:min(len(data), 4096)]
	t := bytes.TrimSpace(head)
	return bytes.HasPrefix(t, []byte("<svg")) || (bytes.HasPrefix(t, []byte("<?xml")) && bytes.Contains(head, []byte("<svg")))
}

// Service uploads files and serves published originals.
type Service struct {
	content  *content.Service
	store    Store
	maxBytes int64
	deriver  *derive.Deriver
}

// New returns a media service. maxBytes is the upload limit (MEDIA_MAX_BYTES).
func New(c *content.Service, store Store, maxBytes int64, opts ...Option) *Service {
	s := &Service{content: c, store: store, maxBytes: maxBytes}
	for _, o := range opts {
		o(s)
	}
	return s
}

// MaxBytes is the upload limit.
func (s *Service) MaxBytes() int64 { return s.maxBytes }

// Upload stores a file and publishes its media record. The record and the file are created together:
// if the file cannot be written, the record is removed again.
func (s *Service) Upload(ctx context.Context, owner, title, filename string, data []byte) (content.Record, error) {
	if int64(len(data)) > s.maxBytes {
		return content.Record{}, ErrTooLarge
	}
	k, err := sniff(data)
	if err != nil {
		return content.Record{}, err
	}
	rec, err := s.content.CreateMedia(ctx, owner, map[string]any{
		"title":    title,
		"filename": filename,
		"mime":     k.mime,
		"bytes":    float64(len(data)),
		"width":    float64(k.width),
		"height":   float64(k.height),
	})
	if err != nil {
		return content.Record{}, err
	}
	name := rec.ID + "." + k.ext
	if perr := s.store.Put(name, data); perr != nil {
		_ = s.content.Delete(ctx, schema.MediaType, rec.ID)
		return content.Record{}, fmt.Errorf("store original: %w", perr)
	}
	return rec, nil
}

// Publish makes an uploaded media record public, so its original and derivatives are served to everyone.
func (s *Service) Publish(ctx context.Context, id string) (content.Record, error) {
	return s.content.Publish(ctx, schema.MediaType, id)
}

// Handler serves GET /media/{id}/original.{ext} for published records, and nothing else.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /media/{id}/{file}", s.publicFile)
	return mux
}

// access says which records a file request may read and how the answer may be cached. Public
// requests see published records only; editor requests see drafts too and are never cached.
type access struct {
	publicOnly bool
	cache      string
}

var publicAccess = access{publicOnly: true, cache: "public, max-age=3600"}

// publicFile answers /media/{id}/original.{ext} and /media/{id}/{preset}.{ext} for published records.
func (s *Service) publicFile(w http.ResponseWriter, r *http.Request) {
	s.serveFile(w, r, r.PathValue("id"), r.PathValue("file"), publicAccess)
}

// ServeAdmin answers the same files for an editor, drafts included. The caller checks that the editor
// may read the record (ADR 0029).
func (s *Service) ServeAdmin(w http.ResponseWriter, r *http.Request, id, file string) {
	if file == "original" {
		// The editor's preview asks for the bare name; the stored format decides the extension.
		rec, err := s.content.Get(r.Context(), schema.MediaType, id, false)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		mime, _ := rec.Data["mime"].(string)
		ext, ok := storedExt[mime]
		if !ok {
			http.NotFound(w, r)
			return
		}
		file = "original." + ext
	}
	s.serveFile(w, r, id, file, access{publicOnly: false, cache: "private, no-store"})
}

// storedExt is the extension each accepted type is served under.
var storedExt = map[string]string{
	"image/jpeg":      "jpg",
	"image/png":       "png",
	"image/gif":       "gif",
	"image/webp":      "webp",
	"image/avif":      "avif",
	"image/svg+xml":   "svg",
	"application/pdf": "pdf",
}

// ThumbnailPath is where the media lists show a record: its thumb preset when the deployment has one
// and the file is not an SVG, otherwise its original. Files that are not images have none.
func (s *Service) ThumbnailPath(ctx context.Context, id string) (string, error) {
	rec, err := s.content.Get(ctx, schema.MediaType, id, false)
	if err != nil {
		return "", err
	}
	mime, _ := rec.Data["mime"].(string)
	return s.ThumbnailFor(id, mime), nil
}

// ThumbnailFor is ThumbnailPath for a caller that already knows the file's type.
func (s *Service) ThumbnailFor(id, mime string) string {
	if !strings.HasPrefix(mime, "image/") {
		return ""
	}
	if mime != "image/svg+xml" && s.deriver != nil && s.deriver.HasPreset("thumb") {
		return "/admin/media/" + id + "/thumb.webp"
	}
	return "/admin/media/" + id + "/original"
}

// serveFile serves an original or a derivative of the record id, as the access allows.
func (s *Service) serveFile(w http.ResponseWriter, r *http.Request, id, file string, a access) {
	ext, ok := strings.CutPrefix(file, "original.")
	if !ok {
		preset, format, cut := strings.Cut(file, ".")
		if !cut {
			http.NotFound(w, r)
			return
		}
		s.serveDerivative(w, r, id, preset, format, a)
		return
	}
	rec, err := s.content.Get(r.Context(), schema.MediaType, id, a.publicOnly)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	mime, _ := rec.Data["mime"].(string)
	if !matches(mime, ext) {
		http.NotFound(w, r)
		return
	}
	data, err := s.store.Get(rec.ID + "." + ext)
	if err != nil {
		http.Error(w, "original is missing", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mime)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", a.cache)
	if mime == "image/svg+xml" {
		// An SVG can run script when opened directly, so it is sandboxed (ADR 0049).
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	_, _ = w.Write(data)
}

// matches reports whether a stored type is served under this extension.
func matches(mime, ext string) bool {
	switch mime {
	case "image/jpeg":
		return ext == "jpg"
	case "image/png", "image/gif", "image/webp", "image/avif":
		return ext == strings.TrimPrefix(mime, "image/")
	case "application/pdf":
		return ext == "pdf"
	case "image/svg+xml":
		return ext == "svg"
	}
	return false
}

// PublicPath is the URL of a record's original, as the public route serves it, or empty for a type
// the uploads do not accept.
func PublicPath(id, mime string) string {
	ext, ok := storedExt[mime]
	if !ok {
		return ""
	}
	return "/media/" + id + "/original." + ext
}
