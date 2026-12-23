package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// The snapshot format, as umlaut writes it.
type manifest struct {
	GeneratedAt string   `json:"generated_at"`
	Types       []string `json:"types"`
}

type index struct {
	Type  string   `json:"type"`
	Count int      `json:"count"`
	IDs   []string `json:"ids"`
}

type object struct {
	ID   string         `json:"id"`
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

// page is one record as the templates show it.
type page struct {
	ID     string
	Label  string
	Fields []field
}

type field struct{ Name, Value string }

// section is one type and its records.
type section struct {
	Name  string
	Count int
	Pages []page
}

// Build reads the snapshot in snapshotDir and writes the site into outDir.
func Build(snapshotDir, outDir string) error {
	var m manifest
	if err := readJSON(filepath.Join(snapshotDir, "manifest.json"), &m); err != nil {
		return err
	}
	var sections []section
	for _, typ := range m.Types {
		if !safeSegment(typ) {
			return fmt.Errorf("manifest names an unsafe type %q", typ)
		}
		var idx index
		if err := readJSON(filepath.Join(snapshotDir, typ, "index.json"), &idx); err != nil {
			return err
		}
		sec := section{Name: typ, Count: idx.Count}
		for _, id := range idx.IDs {
			if !safeSegment(id) {
				return fmt.Errorf("index of %s names an unsafe id %q", typ, id)
			}
			var obj object
			if err := readJSON(filepath.Join(snapshotDir, typ, id+".json"), &obj); err != nil {
				return err
			}
			sec.Pages = append(sec.Pages, toPage(obj))
		}
		sections = append(sections, sec)
	}
	return render(outDir, m, sections)
}

// toPage shapes one object for display: a label from its title or name, and its fields sorted by name.
func toPage(obj object) page {
	p := page{ID: obj.ID, Label: obj.ID}
	for _, key := range []string{"title", "name"} {
		if s := formatValue(obj.Data[key]); s != "" {
			p.Label = s
			break
		}
	}
	names := make([]string, 0, len(obj.Data))
	for k := range obj.Data {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		p.Fields = append(p.Fields, field{Name: k, Value: formatValue(obj.Data[k])})
	}
	return p
}

// formatValue renders one field value as text. Nested values are shown as JSON.
func formatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

func safeSegment(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, `/\`)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// layout wraps every page. Body is HTML produced by the body templates below, which escape their data.
var layout = template.Must(template.New("layout").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>{{.Title}}</title>
<style>body{font-family:system-ui,sans-serif;max-width:48rem;margin:2rem auto;padding:0 1rem;line-height:1.5}
dt{font-weight:600}dd{margin:0 0 .75rem 0}nav a{margin-right:1rem}</style></head><body>
<nav><a href="{{.Root}}index.html">Home</a></nav>
{{.Body}}
<footer><small>Built {{.Generated}} from the public snapshot.</small></footer>
</body></html>
`))

var (
	homeBody = template.Must(template.New("home").Parse(
		`<h1>Site</h1><ul>{{range .}}<li><a href="{{.Name}}/index.html">{{.Name}}</a> ({{.Count}})</li>{{end}}</ul>`))
	listBody = template.Must(template.New("list").Parse(
		`<h1>{{.Name}}</h1><ul>{{range .Pages}}<li><a href="{{.ID}}.html">{{.Label}}</a></li>{{end}}</ul>`))
	detailBody = template.Must(template.New("detail").Parse(
		`<h1>{{.Label}}</h1><dl>{{range .Fields}}<dt>{{.Name}}</dt><dd>{{.Value}}</dd>{{end}}</dl>`))
)

// render writes the home page, one list page per type and one page per record.
func render(outDir string, m manifest, sections []section) error {
	if err := writePage(outDir, "index.html", "Site", "", m.GeneratedAt, homeBody, sections); err != nil {
		return err
	}
	for _, sec := range sections {
		if err := writePage(outDir, sec.Name+"/index.html", sec.Name, "../", m.GeneratedAt, listBody, sec); err != nil {
			return err
		}
		for _, p := range sec.Pages {
			if err := writePage(outDir, sec.Name+"/"+p.ID+".html", p.Label, "../", m.GeneratedAt, detailBody, p); err != nil {
				return err
			}
		}
	}
	return nil
}

// writePage executes body with data, places it in the layout and writes the file at rel under outDir.
func writePage(outDir, rel, title, root, generated string, body *template.Template, data any) error {
	var inner bytes.Buffer
	if err := body.Execute(&inner, data); err != nil {
		return err
	}
	var buf bytes.Buffer
	err := layout.Execute(&buf, map[string]any{
		"Title": title, "Root": root, "Generated": generated, "Body": template.HTML(inner.String()),
	})
	if err != nil {
		return err
	}
	path := filepath.Join(outDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
