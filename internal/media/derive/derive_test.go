package derive

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"
)

var testPresets = []Preset{
	{Name: "thumb", Width: 320, Height: 320, Fit: "cover"},
	{Name: "large", Width: 1600},
}

// fakeTransform records each call and returns a fixed result, so the tests do not decode images.
type fakeTransform struct {
	calls atomic.Int32
	query chan string
	gate  chan struct{}
	err   error
}

func (f *fakeTransform) transform(src []byte, query string, _ gorklet.Limits) (gorklet.Result, error) {
	f.calls.Add(1)
	if f.query != nil {
		select {
		case f.query <- query:
		default:
		}
	}
	if f.gate != nil {
		<-f.gate
	}
	if f.err != nil {
		return gorklet.Result{}, f.err
	}
	return gorklet.Result{Bytes: append([]byte("out:"), src...), Format: "webp"}, nil
}

func newDeriver(t *testing.T, f *fakeTransform, slots int) *Deriver {
	t.Helper()
	d, err := New(Config{CacheDir: t.TempDir(), Presets: testPresets, MaxConcurrent: slots, Transform: f.transform})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestVariant_TransformsOnceAndServesFromDisk(t *testing.T) {
	f := &fakeTransform{}
	d := newDeriver(t, f, 4)
	ctx := context.Background()
	first, err := d.Variant(ctx, Request{MediaID: "m1", Version: "v1", Source: []byte("src"), Preset: "thumb", Format: "webp"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.Variant(ctx, Request{MediaID: "m1", Version: "v1", Source: nil, Preset: "thumb", Format: "webp"})
	if err != nil {
		t.Fatalf("second request = %v; the variant must come from the disk cache", err)
	}
	if !bytes.Equal(first, second) || f.calls.Load() != 1 {
		t.Errorf("calls = %d, bytes equal = %v; want one transform and the same bytes", f.calls.Load(), bytes.Equal(first, second))
	}
}

func TestVariant_ConcurrentRequestsShareOneTransform(t *testing.T) {
	f := &fakeTransform{gate: make(chan struct{})}
	d := newDeriver(t, f, 4)
	ctx := context.Background()
	req := Request{MediaID: "m1", Version: "v1", Source: []byte("src"), Preset: "thumb", Format: "webp"}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := d.Variant(ctx, req)
			errs <- err
		}()
	}
	close(f.gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent request = %v", err)
		}
	}
	if n := f.calls.Load(); n != 1 {
		t.Errorf("transforms = %d for 20 identical requests, want 1 (single flight)", n)
	}
}

func TestVariant_RefusesWhenEverySlotIsBusy(t *testing.T) {
	f := &fakeTransform{gate: make(chan struct{})}
	d := newDeriver(t, f, 1)
	ctx := context.Background()
	busy := make(chan error, 1)
	go func() {
		_, err := d.Variant(ctx, Request{MediaID: "a", Version: "v1", Source: []byte("x"), Preset: "thumb", Format: "webp"})
		busy <- err
	}()
	for f.calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	_, err := d.Variant(ctx, Request{MediaID: "b", Version: "v1", Source: []byte("y"), Preset: "thumb", Format: "webp"})
	if !errors.Is(err, ErrBusy) {
		t.Errorf("second transform with the only slot busy = %v, want ErrBusy", err)
	}
	close(f.gate)
	if err := <-busy; err != nil {
		t.Fatalf("first transform = %v", err)
	}
}

func TestVariant_FocalPointBecomesGravity(t *testing.T) {
	f := &fakeTransform{query: make(chan string, 1)}
	d := newDeriver(t, f, 4)
	_, err := d.Variant(context.Background(), Request{MediaID: "m1", Version: "v1", Source: []byte("src"), Preset: "thumb", Format: "webp", Focal: "fp:0.25:0.75"})
	if err != nil {
		t.Fatal(err)
	}
	q := <-f.query
	for _, want := range []string{"w=320", "h=320", "fit=cover", "f=webp", "gravity=fp%3A0.25%3A0.75"} {
		if !bytes.Contains([]byte(q), []byte(want)) {
			t.Errorf("query %q lacks %q", q, want)
		}
	}
}

func TestVariant_RefusesAnUnknownPresetAndFormat(t *testing.T) {
	d := newDeriver(t, &fakeTransform{}, 4)
	if _, err := d.Variant(context.Background(), Request{MediaID: "m", Version: "v", Source: []byte("x"), Preset: "nope", Format: "webp"}); !errors.Is(err, ErrUnknownPreset) {
		t.Errorf("unknown preset = %v, want ErrUnknownPreset", err)
	}
	if _, err := d.Variant(context.Background(), Request{MediaID: "m", Version: "v", Source: []byte("x"), Preset: "thumb", Format: "exe"}); !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("unknown format = %v, want ErrUnknownFormat", err)
	}
}

func TestVariant_PassesUnsupportedSourceThrough(t *testing.T) {
	f := &fakeTransform{err: gorklet.ErrUnsupportedMedia}
	d := newDeriver(t, f, 4)
	_, err := d.Variant(context.Background(), Request{MediaID: "m", Version: "v", Source: []byte("pdf"), Preset: "thumb", Format: "webp"})
	if !errors.Is(err, gorklet.ErrUnsupportedMedia) {
		t.Errorf("err = %v, want the library's ErrUnsupportedMedia so the caller can answer 404", err)
	}
}

func TestPurge_RemovesEveryVariantOfAMedia(t *testing.T) {
	f := &fakeTransform{}
	cache := t.TempDir()
	d, err := New(Config{CacheDir: cache, Presets: testPresets, MaxConcurrent: 4, Transform: f.transform})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, p := range []string{"thumb", "large"} {
		if _, err := d.Variant(ctx, Request{MediaID: "m1", Version: "v1", Source: []byte("s"), Preset: p, Format: "webp"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Variant(ctx, Request{MediaID: "m2", Version: "v1", Source: []byte("s"), Preset: "thumb", Format: "webp"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Purge("m1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "m1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("cache of m1 still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "m2")); err != nil {
		t.Errorf("purge of m1 removed m2: %v", err)
	}
}
