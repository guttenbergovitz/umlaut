package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

const modelA = "collections:\n  articles:\n    name: Articles\n    fields:\n      title:\n        type: text\n"
const modelB = modelA + "      subtitle:\n        type: text\n"

func storedBaseline(t *testing.T, db string) []byte {
	t.Helper()
	store, err := sqlitestore.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	body, ok, err := store.AppliedModel(context.Background())
	if err != nil || !ok {
		t.Fatalf("AppliedModel = %v, %v", ok, err)
	}
	return body
}

// The baseline is the model the last successful start used. A start that fails after the
// schema gate must leave the old baseline, so the next start still sees the change (umlaut-875).
func TestBuildServer_BaselineIsSavedOnlyWhenTheServerIsBuilt(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.yaml")
	b := filepath.Join(dir, "b.yaml")
	db := filepath.Join(dir, "umlaut.db")
	if err := os.WriteFile(a, []byte(modelA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte(modelB), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, cleanup, err := buildServer([]string{"--schema", a, "--db", db}, noEnv)
	if err != nil {
		t.Fatalf("first start = %v", err)
	}
	cleanup()

	// A username without a password fails after the gate, so the new model must not be saved.
	bad := func(key string) string {
		if key == "UMLAUT_ADMIN_USERNAME" {
			return "root"
		}
		return ""
	}
	if _, _, _, badErr := buildServer([]string{"--schema", b, "--db", db}, bad); badErr == nil {
		t.Fatal("start with a half-set administrator account = nil error, want a refusal")
	}
	if got := storedBaseline(t, db); !bytes.Contains(got, []byte("title")) || bytes.Contains(got, []byte("subtitle")) {
		t.Fatalf("baseline after a failed start = %s, want model A", got)
	}

	_, _, cleanup2, err := buildServer([]string{"--schema", b, "--db", db}, noEnv)
	if err != nil {
		t.Fatalf("second start = %v", err)
	}
	cleanup2()
	if got := storedBaseline(t, db); !bytes.Contains(got, []byte("subtitle")) {
		t.Fatalf("baseline after a successful start = %s, want model B", got)
	}
}
