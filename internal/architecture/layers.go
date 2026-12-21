// Package architecture checks the import rules between layers (ADR 0017). It is used by tests
// only: each rule names a directory and the import paths its Go files must not use.
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Rule forbids the listed import paths in every non-test Go file under Dir (relative to the root).
type Rule struct {
	Dir       string
	Forbidden []string
}

// Violations returns one message per forbidden import found under root. A rule whose directory
// does not exist yet is skipped.
func Violations(root string, rules []Rule) ([]string, error) {
	var out []string
	fset := token.NewFileSet()
	for _, r := range rules {
		dir := filepath.Join(root, r.Dir)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				for _, bad := range r.Forbidden {
					if p == bad || strings.HasPrefix(p, bad+"/") {
						rel, _ := filepath.Rel(root, path)
						out = append(out, rel+": imports "+p+" (forbidden in "+r.Dir+")")
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Layers returns the rules for this repository. module is the module path with a trailing slash.
//
//   - internal/ui imports no domain or presentation package.
//   - The domain packages do not know the admin, the UI or the HTTP layer.
//   - internal/admin reaches data only through services, never through the storage packages.
func Layers(module string) []Rule {
	domain := []string{module + "internal/content", module + "internal/identity", module + "internal/schema", module + "internal/store"}
	presentation := []string{module + "internal/admin", module + "internal/ui", module + "internal/httpapi"}
	return []Rule{
		{Dir: "internal/ui", Forbidden: append(append([]string{}, domain...), module+"internal/admin", module+"internal/httpapi")},
		{Dir: "internal/content", Forbidden: presentation},
		{Dir: "internal/identity", Forbidden: presentation},
		{Dir: "internal/schema", Forbidden: presentation},
		{Dir: "internal/store", Forbidden: presentation},
		{Dir: "internal/admin", Forbidden: []string{module + "internal/store"}},
	}
}
