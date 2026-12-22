package identity

import "testing"

// The RFC 6238 SHA-1 vectors, six digits (the eight-digit values truncated to six).
func TestCodeAt_MatchesRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, tc := range []struct {
		step int64
		want string
	}{
		{1, "287082"},        // T = 59
		{37037036, "081804"}, // T = 1111111109
	} {
		if got := codeAt(secret, tc.step); got != tc.want {
			t.Fatalf("codeAt(step %d) = %s, want %s", tc.step, got, tc.want)
		}
	}
}
