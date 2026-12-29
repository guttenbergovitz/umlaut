package admin

import (
	"fmt"
	"slices"
)

// editorTab is one tab of the record form and the fields on it.
type editorTab struct {
	Title    string
	Label    string
	Names    []string
	Selected bool
}

// tabs groups the main fields by the tab the model names (ADR 0061), or nil when it names none. A
// tab says how many errors it holds, or that something required on it is empty. The first tab with
// an error is open, else the one last worked on, else the first.
func (v editorView) tabs() []editorTab {
	if v.TabOf == nil {
		return nil
	}
	// Fields without a tab are on the first one.
	out := []editorTab{{Title: "Content"}}
	for _, name := range v.Main {
		title := v.TabOf[name]
		if title == "" {
			title = out[0].Title
		}
		i := slices.IndexFunc(out, func(t editorTab) bool { return t.Title == title })
		if i < 0 {
			out, i = append(out, editorTab{Title: title}), len(out)
		}
		out[i].Names = append(out[i].Names, name)
	}
	out = slices.DeleteFunc(out, func(t editorTab) bool { return len(t.Names) == 0 })
	selected, active := -1, 0
	for i := range out {
		errors, empty := 0, false
		for _, name := range out[i].Names {
			n, blank := v.fieldState(name)
			errors += n
			empty = empty || blank && v.Needed[name]
		}
		out[i].Label = out[i].Title
		switch {
		case errors > 0:
			out[i].Label = fmt.Sprintf("%s (%d %s)", out[i].Title, errors, plural(errors, "error", "errors"))
			if selected < 0 {
				selected = i
			}
		case empty:
			out[i].Label += " (required)"
		}
		if slices.Contains(out[i].Names, v.ActiveField) {
			active = i
		}
	}
	if selected < 0 {
		selected = active
	}
	if len(out) > 0 {
		out[selected].Selected = true
	}
	return out
}

// fieldState counts the errors shown on the named field and says whether it is empty.
func (v editorView) fieldState(name string) (errors int, empty bool) {
	for _, f := range v.Fields {
		if f.Name == name {
			return len(f.Errors), f.Value == "" && !f.Checked
		}
	}
	for _, r := range v.Relations {
		if r.Name == name {
			return len(r.Errors), len(r.Picks) == 0
		}
	}
	for _, m := range v.Menus {
		if m.Name == name {
			return len(m.Errors), len(m.Rows) == 0
		}
	}
	for _, s := range v.Structured {
		if s.Name != name {
			continue
		}
		errors, empty = len(s.Errors), true
		for _, e := range s.Entries {
			for _, f := range e.Fields {
				errors += len(f.Errors)
				empty = empty && !s.Repeatable && f.Value == ""
			}
			empty = empty && !s.Repeatable
		}
		return errors, empty
	}
	return 0, false
}
