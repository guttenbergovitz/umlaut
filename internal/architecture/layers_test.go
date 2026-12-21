package architecture_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/architecture"
)

const module = "github.com/guttenbergovitz/umlaut/"

func TestViolations_DetectsForbiddenImport(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "internal/ui/button.go"), `package ui

import _ "github.com/guttenbergovitz/umlaut/internal/content"
`)
	rules := []architecture.Rule{{Dir: "internal/ui", Forbidden: []string{module + "internal/content"}}}
	got, err := architecture.Violations(root, rules)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0], "internal/ui/button.go") {
		t.Fatalf("violations = %v, want one for internal/ui/button.go", got)
	}
}

func TestViolations_AllowsAllowedImports(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "internal/ui/button.go"), `package ui

import _ "strings"
`)
	rules := []architecture.Rule{{Dir: "internal/ui", Forbidden: []string{module + "internal/content"}}}
	got, err := architecture.Violations(root, rules)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("violations = %v, want none", got)
	}
}

func TestLayers_RepositoryRulesHold(t *testing.T) {
	got, err := architecture.Violations("../..", architecture.Layers(module))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range got {
		t.Error(v)
	}
}

func write(t *testing.T, path, src string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}
