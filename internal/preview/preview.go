// Package preview creates and verifies short-lived HMAC-SHA256 tokens that allow a separate
// frontend to read an unpublished draft without holding an editor session or API token (ADR 0053).
package preview

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

const minSecretBytes = 32

var (
	// ErrWeakSecret is returned when the signing secret is shorter than 32 bytes.
	ErrWeakSecret = errors.New("preview: signing secret must be at least 32 bytes")
	// ErrInvalidToken is returned for malformed tokens or signature mismatches.
	ErrInvalidToken = errors.New("preview: invalid preview token")
	// ErrExpiredToken is returned when a validly signed token has expired.
	ErrExpiredToken = errors.New("preview: token has expired")
)

// Sign produces a URL-safe token granting read access to the draft of typ/id until exp.
func Sign(secret []byte, typ, id string, exp time.Time) (string, error) {
	if len(secret) < minSecretBytes {
		return "", ErrWeakSecret
	}
	if typ == "" || id == "" || strings.ContainsAny(typ+id, "|.") {
		return "", ErrInvalidToken
	}
	payload := typ + "|" + id + "|" + strconv.FormatInt(exp.UTC().Unix(), 10)
	enc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := computeMAC(secret, enc)
	return enc + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

// Verify checks the signature and expiration of token against secret and now.
func Verify(secret []byte, token string, now time.Time) (typ, id string, err error) {
	if len(secret) < minSecretBytes {
		return "", "", ErrWeakSecret
	}
	enc, sigEnc, ok := strings.Cut(token, ".")
	if !ok || enc == "" || sigEnc == "" {
		return "", "", ErrInvalidToken
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigEnc)
	if err != nil {
		return "", "", ErrInvalidToken
	}
	wantSig := computeMAC(secret, enc)
	if !hmac.Equal(gotSig, wantSig) {
		return "", "", ErrInvalidToken
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return "", "", ErrInvalidToken
	}
	parts := strings.Split(string(rawPayload), "|")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return "", "", ErrInvalidToken
	}
	expUnix, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", "", ErrInvalidToken
	}
	if now.UTC().Unix() > expUnix {
		return "", "", ErrExpiredToken
	}
	return parts[0], parts[1], nil
}

func computeMAC(secret []byte, message string) []byte {
	h := hmac.New(sha256.New, secret)
	_, _ = h.Write([]byte(message))
	return h.Sum(nil)
}
