package derive

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"
)

// twoColourPNG is 4 × 2: the left half red, the right half blue.
func twoColourPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			c := color.RGBA{R: 255, A: 255}
			if x >= 2 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The transform receives the cropped source, so the crop is applied before the preset is fitted.
func TestVariant_CropIsAppliedBeforeTheTransform(t *testing.T) {
	var seen []byte
	tr := func(src []byte, _ string, _ gorklet.Limits) (gorklet.Result, error) {
		seen = append([]byte(nil), src...)
		return gorklet.Result{Bytes: src, Format: "png"}, nil
	}
	d, err := New(Config{CacheDir: t.TempDir(), Presets: testPresets, MaxConcurrent: 1, Transform: tr})
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Variant(context.Background(), Request{
		MediaID: "m1", Version: "v1", Source: twoColourPNG(t), Preset: "large", Format: "png",
		Crop: &Rect{X: 0.5, Y: 0, W: 0.5, H: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(seen))
	if err != nil {
		t.Fatalf("transform input is not an image: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 2 || b.Dy() != 2 {
		t.Fatalf("cropped source is %dx%d, want 2x2", b.Dx(), b.Dy())
	}
	r, g, bl, _ := img.At(0, 0).RGBA()
	if bl == 0 || r != 0 || g != 0 {
		t.Errorf("top-left pixel is not blue: r=%d g=%d b=%d", r, g, bl)
	}
}

// A crop changes the cache key, so a cropped and an uncropped variant never share a file.
func TestCacheKey_CropIsPartOfTheKey(t *testing.T) {
	plain := cacheKey(Request{MediaID: "m", Version: "v", Preset: "large", Format: "png"})
	cropped := cacheKey(Request{MediaID: "m", Version: "v", Preset: "large", Format: "png", Crop: &Rect{X: 0, Y: 0, W: 0.5, H: 0.5}})
	if plain == cropped {
		t.Fatal("a crop does not change the cache key")
	}
}
