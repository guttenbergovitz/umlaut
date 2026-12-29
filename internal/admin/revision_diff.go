package admin

import (
	"context"
	"encoding/json"
	"html"
	"regexp"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/richtext"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// fieldChange is one field whose value in a saved version differs from the current draft.
type fieldChange struct {
	Name string
	Then string
	Now  string
}

const emptyValue = "(empty)"

// revisionChanges lists what differs between a saved version and the current draft, translations
// included, in the model's field order. Fields the viewer may not see are left out.
func (h *handler) revisionChanges(ctx context.Context, s session, t target, rv content.Revision, rec content.Record) []fieldChange {
	var out []fieldChange
	compare := func(locale string, then, now map[string]any) {
		for _, name := range t.coll.FieldNames() {
			f := t.coll.Fields[name]
			if t.rules[name] == identity.FieldHidden || sameValue(then[name], now[name]) {
				continue
			}
			c := fieldChange{Name: f.DisplayLabel(name), Then: h.shownValue(ctx, s, f, then[name]), Now: h.shownValue(ctx, s, f, now[name])}
			if locale != "" {
				c.Name += " (" + locale + ")"
			}
			if c.Then == c.Now {
				c.Now += "\n(formatting changed)"
			}
			out = append(out, c)
		}
	}
	compare("", rv.Data, rec.Data)
	for _, locale := range h.data.TranslationLocales(t.typ) {
		compare(locale, rv.Translations[locale], rec.Translations[locale])
	}
	return out
}

// sameValue compares stored values by their JSON, so number types do not matter.
func sameValue(a, b any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(x) == string(y)
}

var (
	blockEnd = regexp.MustCompile(`</(p|h[1-6]|li|blockquote|figure|figcaption)>`)
	image    = regexp.MustCompile(`<img[^>]*>`)
	tag      = regexp.MustCompile(`<[^>]*>`)
)

// shownValue is a stored value as an editor reads it: rich text as plain text, references by the
// label of the record when the viewer may read it.
func (h *handler) shownValue(ctx context.Context, s session, f schema.Field, v any) string {
	var text string
	switch {
	case v == nil:
	case f.IsDocument():
		markup, err := richtext.RenderHTML(v)
		if err != nil {
			break
		}
		markup = blockEnd.ReplaceAllString(image.ReplaceAllString(markup, "[image] "), "\n")
		text = html.UnescapeString(tag.ReplaceAllString(markup, ""))
	case f.Type == schema.Menu:
		text = h.shownMenu(ctx, s, f, v)
	case f.Type == schema.Relation || f.IsMediaRef():
		to := f.Target()
		ids, ok := v.([]any)
		if !ok {
			ids = []any{v}
		}
		names := make([]string, 0, len(ids))
		for _, raw := range ids {
			id, _ := raw.(string)
			names = append(names, h.referenceName(ctx, s, to, id))
		}
		text = strings.Join(names, ", ")
	default:
		if f.Type == schema.Select {
			chosen := strings.Split(rawValue(f.Type, v), "\n")
			for i := range chosen {
				chosen[i] = f.Options.Label(chosen[i])
			}
			text = strings.Join(chosen, ", ")
		} else if str, ok := v.(string); ok {
			text = str
		} else if raw, err := json.Marshal(v); err == nil {
			text = string(raw)
		}
	}
	if strings.TrimSpace(text) == "" {
		return emptyValue
	}
	return strings.TrimSpace(text)
}

// referenceName names a referenced record, or gives its ID when the viewer may not read it.
// ponytail: one read per reference per version; cache by ID if histories grow long.
func (h *handler) referenceName(ctx context.Context, s session, typ, id string) string {
	t, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if err != nil {
		return id
	}
	rec, err := h.recordOf(ctx, t, id)
	if err != nil {
		return id
	}
	return label(t.coll, rec, t.rules)
}

// changedNames is the summary line of a version's differences.
func changedNames(changes []fieldChange) string {
	names := make([]string, len(changes))
	for i, c := range changes {
		names[i] = c.Name
	}
	return strings.Join(names, ", ")
}
