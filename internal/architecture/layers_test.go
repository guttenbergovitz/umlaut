package architecture_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/architecture"
)

const module = "github.com/guttenbergovitz/umlaut/"

func TestLayers_RepositoryRulesHold(t *testing.T) {
	got, err := architecture.Violations("../..", module, architecture.Layers())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range got {
		t.Error(v)
	}
	for pkg, allowed := range architecture.Layers() {
		for _, name := range append([]string{pkg}, allowed...) {
			if _, err := os.Stat(filepath.Join("..", name)); err != nil {
				t.Errorf("the rule of %s names a package that does not exist: %s", pkg, name)
			}
		}
	}
}

// Every package is checked: an import outside its list is reported, also below the package.
func TestViolations_ReportsAnImportOutsideTheList(t *testing.T) {
	layers := architecture.Layers()
	for pkg, allowed := range layers {
		root := t.TempDir()
		// admin is imported by no package, so it is forbidden everywhere but in itself.
		bad := "admin"
		if pkg == "admin" {
			bad = "store"
		}
		src := "package x\n\nimport (\n\t_ \"strings\"\n\t_ \"" + module + "internal/" + bad + "\"\n\t_ \"" + module + "internal/" + pkg + "/sub\"\n"
		for _, name := range allowed {
			src += "\t_ \"" + module + "internal/" + name + "\"\n"
		}
		write(t, filepath.Join(root, "internal", pkg, "sub", "x.go"), src+")\n")
		write(t, filepath.Join(root, "internal", pkg, "x_test.go"), src+")\n")
		got, err := architecture.Violations(root, module, layers)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"internal/" + pkg + "/sub/x.go: may not import internal/" + bad}
		if !slices.Equal(got, want) {
			t.Errorf("%s: violations = %v, want %v", pkg, got, want)
		}
	}
}

func TestViolations_ReportsAPackageWithoutARule(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "internal/newcomer/x.go"), "package newcomer\n")
	got, err := architecture.Violations(root, module, architecture.Layers())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"internal/newcomer: not named in architecture.Layers"}; !slices.Equal(got, want) {
		t.Fatalf("violations = %v, want %v", got, want)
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
