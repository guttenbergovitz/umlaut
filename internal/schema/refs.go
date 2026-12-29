package schema

import (
	"fmt"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
)

// Ref is one place a record's data names other records (ADR 0060).
type Ref struct {
	// Field is the top-level field. Entry is the 1-based item of a group or blocks field, and Sub
	// the field inside it; both are empty for a top-level field.
	Field string
	Entry int
	Sub   string
	// Single marks a place inside a group that holds one object, which messages do not number.
	Single bool
	// Def is the reference field. For images in rich text it is an image field and Rich is set.
	Def  Field
	Rich bool
	// Item numbers a menu item by its place in the tree, as in "2.1".
	Item string
	IDs  []string
}

// Where names the place inside Field, to start a message with; empty at the top level.
func (r Ref) Where() string {
	if r.Item != "" {
		return "item " + r.Item + " "
	}
	if r.Entry == 0 {
		return ""
	}
	if r.Single {
		return "field " + r.Sub + " "
	}
	return fmt.Sprintf("item %d field %s ", r.Entry, r.Sub)
}

// Refs lists every reference in a record's data: top-level fields, the entries of groups and blocks,
// and the images in rich text. Data may be partial, as a translation is.
func (c Collection) Refs(data map[string]any) []Ref {
	var out []Ref
	add := func(f Field, v any, at Ref) {
		switch {
		case v == nil:
			return
		case f.Type == RichText:
			at.Def, at.Rich, at.IDs = Field{Type: Image}, true, richtext.MediaIDs(v)
		case f.Type == Relation || f.IsMediaRef():
			at.Def, at.IDs = f, IDs(v)
		}
		if len(at.IDs) > 0 {
			out = append(out, at)
		}
	}
	for _, name := range c.FieldNames() {
		f := c.Fields[name]
		if f.Type == Menu {
			out = append(out, menuRefs(name, f, data[name])...)
			continue
		}
		if f.Type != Group && f.Type != Blocks {
			add(f, data[name], Ref{Field: name})
			continue
		}
		items, ok := data[name].([]any)
		if !ok {
			items = []any{data[name]}
		}
		for i, item := range items {
			m, _ := item.(map[string]any)
			holder := f
			if f.Type == Blocks {
				kind, _ := m["type"].(string)
				holder = f.Blocks[kind]
			}
			for _, sub := range holder.FieldNames() {
				add(holder.Fields[sub], m[sub], Ref{Field: name, Entry: i + 1, Sub: sub, Single: f.Type == Group && !f.Repeatable})
			}
		}
	}
	return out
}

// IDs reads the record IDs a reference value names, a single one or a list, without empty ones.
func IDs(v any) []string {
	var out []string
	switch x := v.(type) {
	case string:
		out = []string{x}
	case []string:
		out = slices.Clone(x)
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return slices.DeleteFunc(out, func(id string) bool { return id == "" })
}

// Targets names the collections a field refers to through reference fields, its own or those of its
// group or blocks. Images in rich text are not counted.
func (f Field) Targets() []string {
	var out []string
	switch f.Type {
	case Relation, Image, File:
		return []string{f.Target()}
	case Menu:
		out = slices.Clone(f.To)
	case Group, Blocks:
		for _, sub := range f.Fields {
			out = append(out, sub.Targets()...)
		}
		for _, block := range f.Blocks {
			for _, sub := range block.Fields {
				out = append(out, sub.Targets()...)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// CanRefer reports whether a record of the collection may name a record of typ.
func (c Collection) CanRefer(typ string) bool {
	for _, f := range c.Fields {
		if slices.Contains(f.Targets(), typ) || typ == MediaType && f.hasRichText() {
			return true
		}
	}
	return false
}

func (f Field) hasRichText() bool {
	if f.Type == RichText {
		return true
	}
	for _, sub := range f.Fields {
		if sub.hasRichText() {
			return true
		}
	}
	for _, block := range f.Blocks {
		if block.hasRichText() {
			return true
		}
	}
	return false
}
