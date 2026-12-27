package admin

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/embed"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// structuredKinds are the field types the editor edits as entries: groups and blocks (ADR 0015 and
// the schema). Each entry holds the text of its sub-fields. A blocks entry also holds its type.
var structuredKinds = map[schema.FieldType]bool{schema.Group: true, schema.Blocks: true}

// maxEntries bounds how many entries one form may post for a field. It protects the server from
// forms with huge index numbers; a field's own max_items is checked by the schema on save.
const maxEntries = 500

var (
	errOnlyOne   = errors.New("the field holds one entry")
	errAtMaximum = errors.New("the field is at its maximum")
)

// entry is one entry of a group or blocks field as the form holds it.
type entry struct {
	Type   string            // blocks only: the chosen block
	Values map[string]string // raw text per sub-field; "on" for a checked boolean
}

// subFields are the sub-fields an entry of f may hold. For blocks they follow the entry's type.
func subFields(f schema.Field, typ string) map[string]schema.Field {
	if f.Type == schema.Blocks {
		return f.Blocks[typ].Fields
	}
	return f.Fields
}

// structuredNames returns the group and blocks fields the viewer may edit.
func structuredNames(coll schema.Collection, rules map[string]identity.FieldRule) map[string]schema.Field {
	out := map[string]schema.Field{}
	for name, f := range coll.Fields {
		if structuredKinds[f.Type] && rules[name] != identity.FieldHidden {
			out[name] = f
		}
	}
	return out
}

// parseEntries reads the entries of one field from a form. Entries are named name.<index>.<sub>;
// a hidden name.<index>.__present keeps an entry with no filled sub-field in the form.
func parseEntries(form url.Values, name string, f schema.Field) []entry {
	prefix := name + "."
	seen := map[int]bool{}
	for key := range form {
		rest, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		idx, _, ok := strings.Cut(rest, ".")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(idx)
		if err != nil || n < 0 || n >= maxEntries {
			continue
		}
		seen[n] = true
	}
	out := make([]entry, 0, len(seen))
	for _, n := range slices.Sorted(maps.Keys(seen)) {
		base := prefix + strconv.Itoa(n) + "."
		e := entry{Values: map[string]string{}}
		if f.Type == schema.Blocks {
			e.Type = form.Get(base + "type")
		}
		for sub, sf := range subFields(f, e.Type) {
			if sf.Type == schema.Boolean {
				if form.Has(base + sub) {
					e.Values[sub] = "on"
				}
				continue
			}
			// Only a reference may hold several values inside an entry (ADR 0060).
			if sf.Multiple {
				e.Values[sub] = strings.Join(form[base+sub], "\n")
				continue
			}
			e.Values[sub] = form.Get(base + sub)
		}
		out = append(out, e)
	}
	return out
}

// entriesData turns the entries of a field into record data. A repeatable field gives a list; a
// single group or blocks gives one object, or nil when it has no entries.
func entriesData(f schema.Field, entries []entry) any {
	build := func(e entry) map[string]any {
		m := map[string]any{}
		if f.Type == schema.Blocks {
			m["type"] = e.Type
		}
		for sub, sf := range subFields(f, e.Type) {
			raw := e.Values[sub]
			switch {
			case sf.Type == schema.Boolean:
				m[sub] = raw == "on"
			case raw == "":
				// An empty text sub-field is left out, as for scalar fields.
			case sf.Multiple:
				m[sub] = distinctIDs(strings.Split(raw, "\n"))
			default:
				m[sub] = typedValue(sf.Type, raw)
			}
		}
		return m
	}
	if !f.Repeatable {
		if len(entries) == 0 {
			return nil
		}
		// A group nobody filled in is not stored (ADR 0061).
		m := build(entries[0])
		for _, v := range m {
			if v != false {
				return m
			}
		}
		return nil
	}
	list := make([]any, 0, len(entries))
	for _, e := range entries {
		list = append(list, build(e))
	}
	return list
}

// entriesFrom reads the stored entries of a field back into form entries.
func entriesFrom(f schema.Field, v any) []entry {
	var items []any
	switch x := v.(type) {
	case []any:
		items = x
	case map[string]any:
		items = []any{x}
	}
	out := make([]entry, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		e := entry{Values: map[string]string{}}
		if f.Type == schema.Blocks {
			e.Type, _ = m["type"].(string)
		}
		for sub, sf := range subFields(f, e.Type) {
			if val, ok := m[sub]; ok {
				if raw := rawValue(sf.Type, val); raw != "" {
					e.Values[sub] = raw
				}
			}
		}
		out = append(out, e)
	}
	return out
}

// applyOperation changes the entries of one field for an add, copy, remove, up or down request.
// The request names the field and the index it acts on. "add.<block>" adds a block of that type.
func applyOperation(f schema.Field, entries []entry, kind string, idx int) ([]entry, error) {
	kind, block, _ := strings.Cut(kind, ".")
	full := func() error {
		if !f.Repeatable && len(entries) > 0 {
			return errOnlyOne
		}
		if f.MaxItems > 0 && len(entries) >= f.MaxItems {
			return errAtMaximum
		}
		return nil
	}
	switch kind {
	case "add":
		if _, known := f.Blocks[block]; f.Type == schema.Blocks && !known {
			return entries, errMalformed
		}
		if err := full(); err != nil {
			return entries, err
		}
		return append(entries, entry{Type: block, Values: map[string]string{}}), nil
	case "copy":
		if idx < 0 || idx >= len(entries) {
			return entries, errMalformed
		}
		if err := full(); err != nil {
			return entries, err
		}
		again := entry{Type: entries[idx].Type, Values: maps.Clone(entries[idx].Values)}
		return slices.Insert(entries, idx+1, again), nil
	case "remove":
		if idx < 0 || idx >= len(entries) {
			return entries, errMalformed
		}
		return slices.Delete(entries, idx, idx+1), nil
	case "up", "down":
		other := idx - 1
		if kind == "down" {
			other = idx + 1
		}
		if idx < 0 || idx >= len(entries) || other < 0 || other >= len(entries) {
			return entries, errMalformed
		}
		entries[idx], entries[other] = entries[other], entries[idx]
		return entries, nil
	}
	return entries, errMalformed
}

// rawValue is the form text of a stored value, the reverse of typedValue.
func rawValue(kind schema.FieldType, v any) string {
	switch kind {
	case schema.Boolean:
		if b, _ := v.(bool); b {
			return "on"
		}
	case schema.Video:
		if value, ok := v.(map[string]any); ok {
			if video, err := embed.FromValue(value); err == nil {
				return video.URL()
			}
		}
	case schema.Number, schema.Integer:
		if n, ok := v.(float64); ok {
			return strconv.FormatFloat(n, 'f', -1, 64)
		}
	case schema.Datetime:
		if s, ok := v.(string); ok {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t.UTC().Format(datetimeLocal)
			}
		}
	case schema.RichText, schema.Table:
		if b, err := json.Marshal(v); err == nil {
			return string(b)
		}
	default:
		if s, ok := v.(string); ok {
			return s
		}
		// A multiple select; options are single lines, so a line break separates them.
		if list, ok := v.([]any); ok {
			chosen := make([]string, 0, len(list))
			for _, item := range list {
				if s, ok := item.(string); ok {
					chosen = append(chosen, s)
				}
			}
			return strings.Join(chosen, "\n")
		}
	}
	return ""
}
