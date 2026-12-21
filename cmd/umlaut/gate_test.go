package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gateBase = `collections:
  articles:
    name: Articles
    fields:
      title:
        type: text
        max_length: 100
      status:
        type: select
        options: [draft, live]
`

func writeModel(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGate_StartsWhenNothingWasApplied(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "umlaut.db")
	_, _, cleanup, err := buildServer([]string{"--schema", writeModel(t, dir, "m.yaml", gateBase), "--db", db}, noEnv)
	if err != nil {
		t.Fatalf("first start error = %v", err)
	}
	cleanup()
}

func TestGate_RefusesABreakingChangeUntilAccepted(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "umlaut.db")
	first := writeModel(t, dir, "m1.yaml", gateBase)
	_, _, cleanup, err := buildServer([]string{"--schema", first, "--db", db}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()

	breaking := writeModel(t, dir, "m2.yaml", strings.Replace(gateBase, "      status:\n        type: select\n        options: [draft, live]\n", "", 1))
	_, _, _, err = buildServer([]string{"--schema", breaking, "--db", db}, noEnv)
	if err == nil || !strings.Contains(err.Error(), "field articles.status removed") {
		t.Fatalf("breaking start error = %v; want the removed field named", err)
	}

	_, _, cleanup2, err := buildServer([]string{"--schema", breaking, "--db", db, "--accept-schema-change"}, noEnv)
	if err != nil {
		t.Fatalf("accepted start error = %v", err)
	}
	cleanup2()

	_, _, cleanup3, err := buildServer([]string{"--schema", breaking, "--db", db}, noEnv)
	if err != nil {
		t.Fatalf("start after accepting error = %v; the accepted model must be the new baseline", err)
	}
	cleanup3()
}

func TestGate_LetsNonBreakingChangesThrough(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "umlaut.db")
	first := writeModel(t, dir, "m1.yaml", gateBase)
	_, _, cleanup, err := buildServer([]string{"--schema", first, "--db", db}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()

	grown := writeModel(t, dir, "m2.yaml", strings.Replace(gateBase, "[draft, live]", "[draft, live, archived]", 1))
	_, _, cleanup2, err := buildServer([]string{"--schema", grown, "--db", db}, noEnv)
	if err != nil {
		t.Fatalf("non-breaking start error = %v", err)
	}
	cleanup2()
}
