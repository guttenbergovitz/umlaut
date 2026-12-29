package schema

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
)

// Names is a list of collection names; the model may write a single one without brackets.
type Names []string

// UnmarshalYAML reads one name or a list of names.
func (n *Names) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var one string
		if err := node.Decode(&one); err != nil {
			return err
		}
		*n = nil
		if one != "" {
			*n = Names{one}
		}
		return nil
	}
	var list []string
	if err := node.Decode(&list); err != nil {
		return err
	}
	*n = list
	return nil
}

// The size of a menu (ADR 0077).
const (
	defaultMenuDepth = 3
	maxMenuDepth     = 5
	MaxMenuItems     = 200
)

// Depth is how many levels a menu may have.
func (f Field) Depth() int {
	if f.MaxDepth == 0 {
		return defaultMenuDepth
	}
	return f.MaxDepth
}

func checkMenuOptions(model *Model, cname, fname string, f Field) error {
	at := fmt.Sprintf("collection %s field %s", cname, fname)
	switch {
	case f.MaxDepth < 0 || f.MaxDepth > maxMenuDepth:
		return fmt.Errorf("%s: max_depth is 1 to %d", at, maxMenuDepth)
	case f.Localized:
		return fmt.Errorf("%s: a menu cannot be localized; its labels are translated inside it", at)
	case f.Repeatable:
		return fmt.Errorf("%s: a menu cannot be repeatable", at)
	}
	seen := map[string]bool{}
	for _, to := range f.To {
		if _, ok := model.Collections[to]; !ok {
			return fmt.Errorf("%s: menu target %q is not a collection", at, to)
		}
		if seen[to] {
			return fmt.Errorf("%s: menu target %q is listed twice", at, to)
		}
		seen[to] = true
	}
	return nil
}

// menuProblems lists what is wrong with a menu, naming each item by its place in the tree.
func menuProblems(f Field, v any) []string {
	items, ok := v.([]any)
	if !ok {
		return []string{"expected a list of menu items"}
	}
	if f.Required && len(items) == 0 {
		return []string{"is required"}
	}
	var out []string
	count := 0
	var walk func(items []any, prefix string, level int)
	walk = func(items []any, prefix string, level int) {
		for i, raw := range items {
			if count++; count > MaxMenuItems {
				return
			}
			num := prefix + strconv.Itoa(i+1)
			item, ok := raw.(map[string]any)
			if !ok {
				out = append(out, "item "+num+" must be an object")
				continue
			}
			for _, msg := range menuItemProblems(f, item) {
				out = append(out, "item "+num+" "+msg)
			}
			children, ok := item["children"].([]any)
			switch {
			case !ok && item["children"] != nil:
				out = append(out, "item "+num+" children must be a list")
			case len(children) > 0 && level >= f.Depth():
				out = append(out, fmt.Sprintf("item %s cannot have items below it: the menu has at most %d levels", num, f.Depth()))
			default:
				walk(children, num+".", level+1)
			}
		}
	}
	walk(items, "", 1)
	if count > MaxMenuItems {
		return []string{fmt.Sprintf("has more than %d items", MaxMenuItems)}
	}
	return out
}

// menuItemProblems checks one item apart from the items below it.
func menuItemProblems(f Field, item map[string]any) []string {
	var out []string
	for _, key := range slices.Sorted(maps.Keys(item)) {
		if !slices.Contains([]string{"label", "record", "url", "children"}, key) {
			out = append(out, "has unknown key "+key)
		}
	}
	record, hasRecord := item["record"]
	address, hasURL := item["url"]
	if hasRecord && hasURL {
		out = append(out, "links to a record and an address; keep one")
	}
	if hasRecord {
		if msg := menuRecordProblem(f, record); msg != "" {
			out = append(out, msg)
		}
	}
	if s, _ := address.(string); hasURL && !richtext.ValidHref(s) {
		out = append(out, "needs an address: http, https, a path such as /contact, or #part")
	}
	label, hasLabel := item["label"]
	switch {
	case hasLabel:
		if msg := menuLabelProblem(f.Locales, label); msg != "" {
			out = append(out, msg)
		}
	case !hasRecord:
		out = append(out, "needs a label")
	}
	return out
}

func menuRecordProblem(f Field, v any) string {
	record, _ := v.(map[string]any)
	typ, _ := record["type"].(string)
	id, _ := record["id"].(string)
	switch {
	case typ != "" && !slices.Contains(f.To, typ):
		return "cannot link to a record of type " + typ
	case typ == "" || id == "" || len(record) != 2:
		return "needs a record: its type and id"
	}
	return ""
}

// menuLabelProblem checks a label: one text, or a text for each language with the default among them.
func menuLabelProblem(locales Locales, v any) string {
	if s, ok := v.(string); ok {
		if strings.TrimSpace(s) == "" {
			return "needs a label"
		}
		return ""
	}
	texts, ok := v.(map[string]any)
	if !ok || locales.Default == "" {
		return "label must be a text"
	}
	for _, locale := range slices.Sorted(maps.Keys(texts)) {
		if !slices.Contains(locales.Supported, locale) {
			return "label has unknown language " + locale
		}
		if s, ok := texts[locale].(string); !ok || strings.TrimSpace(s) == "" {
			return "label in " + locale + " must be a text"
		}
	}
	if _, ok := texts[locales.Default]; !ok {
		return "needs a label in " + locales.Default
	}
	return ""
}

// menuRefs lists the records a menu links to, one reference for each item. A type the model no
// longer lists is left out, since it may not exist.
func menuRefs(name string, f Field, v any) []Ref {
	var out []Ref
	var walk func(v any, prefix string)
	walk = func(v any, prefix string) {
		items, _ := v.([]any)
		for i, raw := range items {
			item, _ := raw.(map[string]any)
			num := prefix + strconv.Itoa(i+1)
			record, _ := item["record"].(map[string]any)
			typ, _ := record["type"].(string)
			if ids := IDs(record["id"]); len(ids) > 0 && slices.Contains(f.To, typ) {
				out = append(out, Ref{Field: name, Item: num, Def: Field{Type: Relation, To: Names{typ}}, IDs: ids})
			}
			walk(item["children"], num+".")
		}
	}
	walk(v, "")
	return out
}

// menuChanges compares the options of a menu. Fewer levels or types can refuse stored menus.
func menuChanges(path string, old, new Field) []Change {
	var out []Change
	for _, to := range old.To {
		if !slices.Contains(new.To, to) {
			out = append(out, Change{fmt.Sprintf("field %s no longer links to %s", path, to), true})
		}
	}
	for _, to := range new.To {
		if !slices.Contains(old.To, to) {
			out = append(out, Change{fmt.Sprintf("field %s may link to %s", path, to), false})
		}
	}
	if old.Depth() != new.Depth() {
		out = append(out, Change{fmt.Sprintf("field %s max_depth %d -> %d", path, old.Depth(), new.Depth()), new.Depth() < old.Depth()})
	}
	return out
}

// menuSchema writes the tree out level by level, so the depth limit is part of the schema.
func menuSchema(f Field) map[string]any {
	text := map[string]any{"type": "string", "minLength": 1}
	label := text
	if f.Locales.Default != "" {
		languages := map[string]any{}
		for _, locale := range f.Locales.Supported {
			languages[locale] = text
		}
		label = map[string]any{"oneOf": []any{text, map[string]any{
			"type": "object", "additionalProperties": false, "properties": languages, "required": []string{f.Locales.Default},
		}}}
	}
	var level func(n int) map[string]any
	level = func(n int) map[string]any {
		props := map[string]any{"label": label, "url": text, "children": map[string]any{"type": "array", "maxItems": 0}}
		if n > 1 {
			props["children"] = level(n - 1)
		}
		if len(f.To) > 0 {
			props["record"] = map[string]any{
				"type": "object", "additionalProperties": false, "required": []string{"type", "id"},
				"properties": map[string]any{"type": map[string]any{"enum": []string(f.To)}, "id": text},
			}
		}
		return map[string]any{"type": "array", "items": map[string]any{
			"type": "object", "additionalProperties": false, "properties": props,
			"not":   map[string]any{"required": []string{"record", "url"}},
			"anyOf": []any{map[string]any{"required": []string{"label"}}, map[string]any{"required": []string{"record"}}},
		}}
	}
	out := level(f.Depth())
	out["maxItems"] = MaxMenuItems
	return out
}
