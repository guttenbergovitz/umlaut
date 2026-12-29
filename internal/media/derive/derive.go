// Package derive builds image variants of media originals with gorklet's transform library (ADR
// 0026). It owns what the library does not: a disk cache of variants, one transform per variant at a
// time, a bound on concurrent transforms and purge when an original changes.
package derive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"
)

var (
	// ErrBusy means every transform slot is in use. The caller answers 503 with Retry-After.
	ErrBusy = errors.New("derive: transforms are busy")
	// ErrUnknownPreset means the preset is not in the configured table.
	ErrUnknownPreset = errors.New("derive: unknown preset")
	// ErrUnknownFormat means the output format is not one the derivatives support.
	ErrUnknownFormat = errors.New("derive: unknown format")
)

// Preset is a named derivative: a target size and how it fits. Its name is the URL segment.
type Preset struct {
	Name   string
	Width  int
	Height int
	Fit    string
}

// Request is one derivative of one original. Version changes whenever the original changes, so
// a replaced original never serves an old variant. Focal is an "fp:<x>:<y>" anchor, or empty.
type Request struct {
	MediaID string
	Version string
	Source  []byte
	Preset  string
	Format  string
	Focal   string
	// Crop, when set, cuts the source before the preset is fitted (ADR 0028). The original is not changed.
	Crop *Rect
}

// Rect is a crop as fractions of the source image: origin and size, each within [0, 1].
type Rect struct {
	X, Y, W, H float64
}

// ErrBadCrop means the crop does not lie inside the source. Content validation refuses such a crop, so
// reaching this error means the stored record is inconsistent.
var ErrBadCrop = errors.New("derive: crop is outside the image")

// TransformFunc is gorklet.Transform; tests substitute their own.
type TransformFunc func(src []byte, query string, lim gorklet.Limits) (gorklet.Result, error)

// Config is the deriver's setup.
type Config struct {
	CacheDir      string
	Presets       []Preset
	MaxConcurrent int
	Limits        gorklet.Limits
	Transform     TransformFunc
}

// outputFormats maps the extensions a URL may name to gorklet's format names.
var outputFormats = map[string]string{"webp": "webp", "jpg": "jpeg", "jpeg": "jpeg", "png": "png", "avif": "avif"}

type flight struct {
	done chan struct{}
	data []byte
	err  error
}

// Deriver builds and caches variants. It is safe for concurrent use.
type Deriver struct {
	cfg     Config
	presets map[string]Preset
	slots   chan struct{}

	mu      sync.Mutex
	flights map[string]*flight
}

// New checks the configuration and returns a deriver.
func New(cfg Config) (*Deriver, error) {
	if cfg.CacheDir == "" {
		return nil, errors.New("derive: cache directory is required")
	}
	if cfg.MaxConcurrent < 1 {
		return nil, errors.New("derive: at least one transform slot is required")
	}
	if cfg.Limits == (gorklet.Limits{}) {
		cfg.Limits = gorklet.DefaultLimits()
	}
	if cfg.Transform == nil {
		cfg.Transform = gorklet.Transform
	}
	presets := make(map[string]Preset, len(cfg.Presets))
	for _, p := range cfg.Presets {
		if p.Name == "" || p.Width < 0 || p.Height < 0 {
			return nil, fmt.Errorf("derive: preset %q is invalid", p.Name)
		}
		presets[p.Name] = p
	}
	return &Deriver{
		cfg:     cfg,
		presets: presets,
		slots:   make(chan struct{}, cfg.MaxConcurrent),
		flights: map[string]*flight{},
	}, nil
}

// Variant returns the encoded derivative for a request, from the disk cache or freshly built.
func (d *Deriver) Variant(ctx context.Context, req Request) ([]byte, error) {
	if _, ok := d.presets[req.Preset]; !ok {
		return nil, ErrUnknownPreset
	}
	format, ok := outputFormats[req.Format]
	if !ok {
		return nil, ErrUnknownFormat
	}
	if err := checkID(req.MediaID); err != nil {
		return nil, err
	}
	key := cacheKey(req)
	path := filepath.Join(d.cfg.CacheDir, req.MediaID, key+"."+req.Format)

	d.mu.Lock()
	if f, ok := d.flights[key]; ok {
		d.mu.Unlock()
		select {
		case <-f.done:
			return f.data, f.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	// Checked under the lock: a build that finished between the first look and now has written
	// its file, so no second build starts for the same variant.
	if b, err := os.ReadFile(path); err == nil {
		d.mu.Unlock()
		return b, nil
	}
	f := &flight{done: make(chan struct{})}
	d.flights[key] = f
	d.mu.Unlock()

	f.data, f.err = d.build(req, format, path)

	d.mu.Lock()
	delete(d.flights, key)
	d.mu.Unlock()
	close(f.done)
	return f.data, f.err
}

// build transforms the source under a free slot and stores the result.
func (d *Deriver) build(req Request, format, path string) ([]byte, error) {
	select {
	case d.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	defer func() { <-d.slots }()

	src := req.Source
	if req.Crop != nil {
		cropped, err := cropSource(req.Source, *req.Crop)
		if err != nil {
			return nil, err
		}
		src = cropped
	}
	res, err := d.cfg.Transform(src, d.query(req, format), d.cfg.Limits)
	if err != nil {
		return nil, err
	}
	if err := writeFile(path, res.Bytes); err != nil {
		return nil, err
	}
	return res.Bytes, nil
}

// query is gorklet's query for the preset, the format and the focal point.
func (d *Deriver) query(req Request, format string) string {
	p := d.presets[req.Preset]
	v := url.Values{}
	if p.Width > 0 {
		v.Set("w", strconv.Itoa(p.Width))
	}
	if p.Height > 0 {
		v.Set("h", strconv.Itoa(p.Height))
	}
	if p.Fit != "" {
		v.Set("fit", p.Fit)
	}
	v.Set("f", format)
	if req.Focal != "" {
		v.Set("gravity", req.Focal)
	}
	return v.Encode()
}

// Purge removes every cached variant of a media record, after its original changed or was deleted.
func (d *Deriver) HasPreset(name string) bool {
	_, ok := d.presets[name]
	return ok
}

func (d *Deriver) Purge(mediaID string) error {
	if err := checkID(mediaID); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(d.cfg.CacheDir, mediaID))
}

// cacheKey identifies a variant by everything that changes its bytes.
func cacheKey(req Request) string {
	h := sha256.New()
	for _, part := range []string{req.MediaID, req.Version, req.Preset, req.Format, req.Focal} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	if c := req.Crop; c != nil {
		_, _ = fmt.Fprintf(h, "crop:%g,%g,%g,%g", c.X, c.Y, c.W, c.H)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// checkID refuses a media ID that could name a path outside the cache.
func checkID(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
		return errors.New("derive: media ID is not a safe path segment")
	}
	return nil
}

// writeFile stores a variant atomically: a temporary file in the same directory, then a rename.
func writeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "variant-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

// PresetNames returns the configured preset names sorted alphabetically.
func (d *Deriver) PresetNames() []string {
	names := make([]string, 0, len(d.presets))
	for name := range d.presets {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
