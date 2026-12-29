// Package architecture checks the import rules between packages (ADR 0017). It is used by tests only.
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Layers names, for every package directly under internal/, the other internal packages it may import.
// A package covers the directories below it. The commands in cmd/ put the parts together and may
// import all of them.
func Layers() map[string][]string {
	return map[string][]string{
		// Shared helpers: they know nothing of the rest.
		"architecture": {},
		"embed":        {},
		"preview":      {},
		"richtext":     {"embed"},
		"smtpmail":     {},
		"sesmail":      {},
		// The UI kit does not know the domain.
		"ui": {},
		// The domain does not know storage, delivery or presentation.
		"schema":   {"embed", "richtext"},
		"content":  {"schema"},
		"identity": {},
		// Delivery uses the domain. It does not know storage or presentation.
		"webauth":  {"identity"},
		"oidc":     {"identity"},
		"forms":    {"identity", "schema", "webauth"},
		"webhook":  {"content"},
		"snapshot": {"content", "richtext", "schema"},
		"media":    {"content", "schema", "snapshot"},
		// Storage implements the interfaces that the domain and delivery declare.
		"store": {"content", "forms", "identity", "oidc", "schema", "webhook"},
		// Presentation reaches data through services, never through storage.
		"httpapi": {"content", "identity", "preview", "schema", "webauth"},
		"admin": {
			"content", "embed", "forms", "identity", "media", "oidc", "preview", "richtext", "schema", "ui", "webauth", "webhook",
		},
	}
}

// Violations returns one message for each import that layers does not allow in the non-test Go files
// under root/internal, and one for each package there that layers does not name. module is the module
// path with a trailing slash.
func Violations(root, module string, layers map[string][]string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "internal"))
	if err != nil {
		return nil, err
	}
	var out []string
	fset := token.NewFileSet()
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pkg := e.Name()
		allowed, known := layers[pkg]
		if !known {
			out = append(out, "internal/"+pkg+": not named in architecture.Layers")
			continue
		}
		err := filepath.WalkDir(filepath.Join(root, "internal", pkg), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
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
				rest, ours := strings.CutPrefix(p, module)
				if !ours {
					continue
				}
				to, internal := strings.CutPrefix(rest, "internal/")
				to, _, _ = strings.Cut(to, "/")
				if internal && (to == pkg || slices.Contains(allowed, to)) {
					continue
				}
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				out = append(out, filepath.ToSlash(rel)+": may not import "+rest)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
