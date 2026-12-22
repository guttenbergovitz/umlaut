package derive

import (
	"errors"
	"fmt"
)

// MaxSourcePixels bounds the pixel count of an original before it is decoded. A decoder
// allocates width*height samples, so the bound is checked from the header alone.
const MaxSourcePixels = 25_000_000

// ErrSourceSize means the original has no size, or more pixels than MaxSourcePixels.
var ErrSourceSize = errors.New("derive: image is empty or larger than the pixel limit")

// CheckSourcePixels refuses an image whose header declares an empty or oversized canvas.
// Callers run it on the dimensions from image.DecodeConfig, before any full decode.
func CheckSourcePixels(width, height int) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("%w: %dx%d", ErrSourceSize, width, height)
	}
	if int64(width)*int64(height) > MaxSourcePixels {
		return fmt.Errorf("%w: %dx%d", ErrSourceSize, width, height)
	}
	return nil
}
