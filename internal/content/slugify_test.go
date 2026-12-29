package content

import "testing"

// The server makes the same address as the panel's script does (assets/admin.js).
func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Spring programme in Łódź": "spring-programme-in-lodz",
		"Zażółć gęślą jaźń":        "zazolc-gesla-jazn",
		"ZAŻÓŁĆ":                   "zazolc",
		"Straße, Æsir & Øre":       "strasse-aesir-ore",
		"Đà Nẵng":                  "da-nang",
		"  --Ü 2/3--  ":            "u-2-3",
		"Καλημέρα":                 "",
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCutSlug(t *testing.T) {
	for _, c := range []struct {
		slug, suffix string
		limit        int
		want         string
	}{
		{"one-two-three", "", 0, "one-two-three"},
		{"one-two-three", "", 13, "one-two-three"},
		{"one-two-three", "", 12, "one-two"},
		{"one-two-three", "", 7, "one-two"},
		{"one-two-three", "", 8, "one-two"},
		{"one-two-three", "-2", 13, "one-two-2"},
		{"abcdefgh", "", 5, "abcde"},
		{"abcdefgh", "-10", 5, "ab-10"},
	} {
		if got := cutSlug(c.slug, c.limit, c.suffix); got != c.want {
			t.Errorf("cutSlug(%q, %d, %q) = %q, want %q", c.slug, c.limit, c.suffix, got, c.want)
		}
	}
}
