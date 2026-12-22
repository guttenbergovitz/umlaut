// Package password hashes and checks account passwords with Argon2id (ADR 0012).
// Each hash records its own parameters, so stronger defaults never break old hashes.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// ErrEmpty is returned when asked to hash an empty password.
var ErrEmpty = errors.New("password is empty")

type params struct {
	memoryKiB   uint32
	iterations  uint32
	parallelism uint8
}

// defaults follow the OWASP guidance for Argon2id, with more memory than its minimum.
var defaults = params{memoryKiB: 64 * 1024, iterations: 3, parallelism: 2}

const (
	saltLen = 16
	keyLen  = 32
)

// Cost is the Argon2id work factor used for new hashes. Use Default outside tests.
type Cost struct{ p params }

// Default is the production work factor.
var Default = Cost{defaults}

// Minimal is the cheapest work factor. It exists so tests do not pay for production hashing on every
// account; never use it for a real password.
func Minimal() Cost {
	return Cost{params{memoryKiB: 8, iterations: 1, parallelism: 1}}
}

// Hash returns the PHC-format encoding of the password under the default work factor.
func Hash(pw string) (string, error) {
	return hashWith(pw, defaults)
}

// HashWith returns the PHC-format encoding of the password under the given work factor. The
// encoding records the factor, so Verify needs no cost.
func HashWith(pw string, c Cost) (string, error) {
	return hashWith(pw, c.p)
}

func hashWith(pw string, p params) (string, error) {
	if pw == "" {
		return "", ErrEmpty
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	key := argon2.IDKey([]byte(pw), salt, p.iterations, p.memoryKiB, p.parallelism, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memoryKiB, p.iterations, p.parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify reports whether pw matches the encoding. A malformed encoding is an error,
// not a mismatch, so a corrupted row is noticed rather than silently refused.
func Verify(pw, enc string) (bool, error) {
	parts := strings.Split(enc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errors.New("password hash is not an argon2id encoding")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("password hash has an unsupported version")
	}
	var p params
	var par int
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memoryKiB, &p.iterations, &par); err != nil {
		return false, errors.New("password hash has malformed parameters")
	}
	p.parallelism = uint8(par)
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("password hash salt: %w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("password hash digest: %w", err)
	}
	got := argon2.IDKey([]byte(pw), salt, p.iterations, p.memoryKiB, p.parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
