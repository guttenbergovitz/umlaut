package derive

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"

	// Decoders for the originals the upload accepts.
	_ "image/gif"
	_ "image/jpeg"

	_ "golang.org/x/image/webp"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"
)

// cropSource returns the source cut to the crop, encoded as PNG so the transform reads it losslessly.
// The rectangle is widened to whole pixels and then clipped to the image.
func cropSource(src []byte, c Rect) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", gorklet.ErrUnsupportedMedia, err)
	}
	if err := CheckSourcePixels(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", gorklet.ErrUnsupportedMedia, err)
	}
	b := img.Bounds()
	r := image.Rect(
		b.Min.X+int(math.Floor(c.X*float64(b.Dx()))),
		b.Min.Y+int(math.Floor(c.Y*float64(b.Dy()))),
		b.Min.X+int(math.Ceil((c.X+c.W)*float64(b.Dx()))),
		b.Min.Y+int(math.Ceil((c.Y+c.H)*float64(b.Dy()))),
	).Intersect(b)
	if r.Empty() {
		return nil, ErrBadCrop
	}
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
