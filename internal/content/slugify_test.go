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
