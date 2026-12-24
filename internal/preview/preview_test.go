package preview

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSignAndVerify_RoundTripExpiryAndTampering(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

	tok, err := Sign(secret, "articles", "00000042", now.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("Sign error = %v", err)
	}

	typ, id, err := Verify(secret, tok, now.Add(time.Minute))
	if err != nil || typ != "articles" || id != "00000042" {
		t.Fatalf("Verify = (%q, %q, %v), want (articles, 00000042, nil)", typ, id, err)
	}

	if _, _, err = Verify(secret, tok, now.Add(6*time.Minute)); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expired Verify error = %v, want ErrExpiredToken", err)
	}

	other := []byte(strings.Repeat("x", 32))
	if _, _, err = Verify(other, tok, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong secret Verify error = %v, want ErrInvalidToken", err)
	}

	if _, _, err = Verify(secret, tok+"a", now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered Verify error = %v, want ErrInvalidToken", err)
	}

	if _, err = Sign([]byte("short"), "articles", "1", now); !errors.Is(err, ErrWeakSecret) {
		t.Fatalf("weak secret Sign error = %v, want ErrWeakSecret", err)
	}
}
