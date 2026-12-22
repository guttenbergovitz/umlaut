package derive

import "testing"

// An original is decoded in full before it is cropped or transformed, so its pixel count must be
// bounded before any decode (umlaut-89n).
func TestCheckSourcePixels_RefusesImagesOverTheLimit(t *testing.T) {
	if err := CheckSourcePixels(5000, 5000); err != nil {
		t.Errorf("a %d-pixel image is refused: %v", MaxSourcePixels, err)
	}
	if err := CheckSourcePixels(5001, 5000); err == nil {
		t.Error("an image over the pixel limit is accepted")
	}
	if err := CheckSourcePixels(0, 10); err == nil {
		t.Error("an image with no width is accepted")
	}
}
