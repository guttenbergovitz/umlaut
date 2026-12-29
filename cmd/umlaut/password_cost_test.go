package main

import (
	"os"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

// TestMain switches buildApp password hashing to the test-only Minimal cost factor for this test
// binary. Production serve keeps password.Default (64 MiB Argon2id).
func TestMain(m *testing.M) {
	appPasswordCost = password.Minimal()
	os.Exit(m.Run())
}
