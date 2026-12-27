package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// pick is one choice in a relation picker.
type pick struct {
	ID       string
	Label    string
	Selected bool
}

// relationView is one relation field of the record form. A read-only relation lists its stored
// choices as text. An editable one offers a picker, and keeps its stored choices even when the
// search does not match them, so saving cannot drop them.
type relationView struct {
	Name     string
	Caption  string
	Multiple bool
	ReadOnly bool
	Search   string
	Picks    []pick
	Note     string
	Errors   []string
	// CanCreate says the viewer may create a record of the target type here; NewFields are the
	// inputs for that record, named <field>__new.<sub>.
	CanCreate bool
	NewFields []editorField
	// Target is the type a single choice names. FilterJSON is the relation's filter as the picker
	// reads it, a JSON object (ADR 0024); empty when there is none.
	Target     string
	FilterJSON string
}

// selectedIDs reads the IDs a relation holds: one ID, or a list of them.
func selectedIDs(v any) []string {
	switch x := v.(type) {
	case string:
		if x != "" {
			return []string{x}
		}
	case []string:
		return x
	case []any:
		var out []string
		for _, it := range x {
			if s, ok := it.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// relationFields lists the relation fields the viewer may see, by name.
func relationFields(coll schema.Collection, rules map[string]identity.FieldRule) map[string]schema.Field {
	out := map[string]schema.Field{}
	for name, f := range coll.Fields {
		if (f.Type == schema.Relation || f.IsMediaRef()) && !f.Hidden && rules[name] != identity.FieldHidden {
			f.To = f.Target()
			out[name] = f
		}
	}
	return out
}

// hiddenFields names the fields of a type the viewer may not see.
func hiddenFields(rules map[string]identity.FieldRule) []string {
	var out []string
	for name, r := range rules {
		if r == identity.FieldHidden {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// labelsOf names records of a type for the viewer. A record the viewer may not read shows its ID,
// so a label cannot reveal it exists.
func (h *handler) labelsOf(ctx context.Context, s session, typ string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = id
	}
	tgt, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		rec, err := h.recordOf(ctx, tgt, id)
		if errors.Is(err, errNoRecord) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = label(tgt.coll, rec, tgt.rules)
	}
	return out, nil
}

// relationViews builds the relation fields of a form. selected holds the choices to show for each
// field; search holds the search text typed for each field.
func (h *handler) relationViews(ctx context.Context, s session, coll schema.Collection, rules map[string]identity.FieldRule, selected map[string][]string, search map[string]string) ([]relationView, error) {
	fields := relationFields(coll, rules)
	var out []relationView
	for _, name := range coll.FieldNames() {
		f, ok := fields[name]
		if !ok {
			continue
		}
		rv, err := h.picker(ctx, s, name, name, f, rules[name] == identity.FieldReadOnly, selected[name], search[name])
		if err != nil {
			return nil, err
		}
		out = append(out, rv)
	}
	return out, nil
}

// picker builds one reference field of a form: the field named name, shown under its label or
// caption, with sel chosen.
func (h *handler) picker(ctx context.Context, s session, name, caption string, f schema.Field, readOnly bool, sel []string, search string) (relationView, error) {
	rv := relationView{Name: name, Caption: required(f.DisplayLabel(caption), f), Multiple: f.Multiple, ReadOnly: readOnly, Search: search, Target: f.To}
	if f.Type == schema.Image {
		rv.Target += ":image"
	}
	if f.Filter != nil {
		if b, err := json.Marshal(f.Filter); err == nil {
			rv.FilterJSON = string(b)
		}
	}
	if !rv.ReadOnly {
		tgt, err := h.loadTarget(ctx, s, f.To, identity.ActionRead)
		switch {
		case errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType):
			// The viewer cannot choose from this type, so the stored choices stay as they are.
			rv.ReadOnly = true
		case err != nil:
			return rv, err
		default:
			var opts []content.Option
			opts, err = h.data.Options(ctx, f.To, content.OptionQuery{
				Pattern: schema.ImplicitPattern,
				ID:      rv.Search,
				OwnedBy: ownedBy(tgt),
				Filter:  f.Filter,
				Hidden:  hiddenFields(tgt.rules),
			})
			if err != nil {
				return rv, fmt.Errorf("options of %s: %w", f.To, err)
			}
			matched := map[string]bool{}
			for _, o := range opts {
				matched[o.ID] = true
				rv.Picks = append(rv.Picks, pick{ID: o.ID, Label: o.Label, Selected: slices.Contains(sel, o.ID)})
			}
			var missing []string
			for _, id := range sel {
				if id != "" && !matched[id] {
					missing = append(missing, id)
				}
			}
			if len(missing) > 0 {
				var labels map[string]string
				labels, err = h.labelsOf(ctx, s, f.To, missing)
				if err != nil {
					return rv, err
				}
				var kept []pick
				for _, id := range missing {
					kept = append(kept, pick{ID: id, Label: labels[id], Selected: true})
				}
				rv.Picks = append(kept, rv.Picks...)
			}
			rv.CanCreate, rv.NewFields, err = h.newRelatedFields(ctx, s, name, f.To)
			if err != nil {
				return rv, err
			}
			if len(opts) == content.MaxOptions {
				rv.Note = fmt.Sprintf("Showing the first %d matches. Search to narrow them.", content.MaxOptions)
			}
		}
	}
	if rv.ReadOnly {
		labels, err := h.labelsOf(ctx, s, f.To, slices.DeleteFunc(slices.Clone(sel), func(id string) bool { return id == "" }))
		if err != nil {
			return rv, err
		}
		for _, id := range slices.DeleteFunc(slices.Clone(sel), func(id string) bool { return id == "" }) {
			rv.Picks = append(rv.Picks, pick{ID: id, Label: labels[id], Selected: true})
		}
	}
	return rv, nil
}

// sectionPickers gives every reference sub-field of the groups and blocks on the form its picker.
// ponytail: a record cannot be created from inside a section; choose an existing one.
func (h *handler) sectionPickers(ctx context.Context, s session, v *editorView, form url.Values) error {
	for _, sv := range v.Structured {
		for _, e := range sv.Entries {
			for i := range e.Fields {
				f := &e.Fields[i]
				if f.Ref == nil {
					continue
				}
				rv, err := h.picker(ctx, s, f.Name, f.Caption, *f.Ref, f.ReadOnly, strings.Split(f.Value, "\n"), form.Get(f.Name+"_search"))
				if err != nil {
					return err
				}
				rv.CanCreate = false
				rv.Errors = f.Errors
				f.Relation = &rv
			}
		}
	}
	return nil
}

// ownedBy is the owner a picker of this target keeps to, under own scope. Empty means no limit.
func ownedBy(t target) string {
	if t.scope == identity.ScopeOwn {
		return t.s.user.ID
	}
	return ""
}

// chooseRelations refuses a reference choice the viewer may not make, in a field or in a section. A
// choice already stored in the field is kept as it is. A new one must be a record the viewer may
// read, or the save is refused with the same message the service gives for a missing target, so a
// hidden record does not show as existing.
func (h *handler) chooseRelations(ctx context.Context, s session, coll schema.Collection, rules map[string]identity.FieldRule, posted, stored map[string]any) ([]schema.FieldError, error) {
	had := map[[3]string]bool{}
	for _, ref := range coll.Refs(stored) {
		for _, id := range ref.IDs {
			had[[3]string{ref.Field, ref.Def.Target(), id}] = true
		}
	}
	var problems []schema.FieldError
	for _, ref := range coll.Refs(posted) {
		rule := rules[ref.Field]
		if ref.Rich || rule == identity.FieldReadOnly || rule == identity.FieldHidden {
			continue
		}
		to := ref.Def.Target()
		for _, id := range ref.IDs {
			if had[[3]string{ref.Field, to, id}] {
				continue
			}
			tgt, err := h.loadTarget(ctx, s, to, identity.ActionRead)
			if err == nil {
				_, err = h.recordOf(ctx, tgt, id)
			}
			if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) || errors.Is(err, errNoRecord) {
				problems = append(problems, schema.FieldError{Field: ref.Field, Message: ref.Where() + "must name an existing " + to + " record", Entry: ref.Entry, Sub: ref.Sub})
				break
			}
			if err != nil {
				return nil, err
			}
		}
	}
	return problems, nil
}

// relationSelection gives the choices to show for each relation: the posted ones for an editable
// field, the stored ones for a read-only field, which a form does not post.
func relationSelection(coll schema.Collection, rules map[string]identity.FieldRule, posted, stored map[string]any) map[string][]string {
	out := map[string][]string{}
	for name := range relationFields(coll, rules) {
		if rules[name] == identity.FieldReadOnly {
			out[name] = selectedIDs(stored[name])
		} else {
			out[name] = selectedIDs(posted[name])
		}
	}
	return out
}

// distinctIDs reads the IDs a multiple relation posted, without repeats, in the order posted. The
// result is never nil, so a save with nothing chosen clears the field.
func distinctIDs(vals []string) []any {
	out := []any{}
	seen := map[string]bool{}
	for _, v := range vals {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// formRelations builds the relation fields of a form from what it posted and what is stored, and
// attaches the save errors that name them.
func (h *handler) formRelations(ctx context.Context, s session, t target, v *editorView, form url.Values, posted, stored map[string]any, verr *content.ValidationError) ([]relationView, error) {
	search := map[string]string{}
	for name := range relationFields(t.coll, t.rules) {
		search[name] = form.Get(name + "_search")
	}
	if err := h.sectionPickers(ctx, s, v, form); err != nil {
		return nil, err
	}
	rels, err := h.relationViews(ctx, s, t.coll, t.rules, relationSelection(t.coll, t.rules, posted, stored), search)
	if err != nil {
		return nil, err
	}
	if verr != nil {
		for i := range rels {
			for _, fe := range verr.Errors {
				if fe.Field == rels[i].Name {
					rels[i].Errors = append(rels[i].Errors, fe.Message)
				}
			}
		}
	}
	return rels, nil
}

// newRelatedFields says whether the viewer may create a record of typ from this relation, and the
// inputs for it. Only text-like fields take part; a boolean or a structured field is set on the
// record later. A viewer without create on typ gets no inputs.
func (h *handler) newRelatedFields(ctx context.Context, s session, relName, typ string) (bool, []editorField, error) {
	tgt, err := h.loadTarget(ctx, s, typ, identity.ActionCreate)
	if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	var out []editorField
	editable := editableFields(tgt.coll, tgt.rules)
	for _, name := range tgt.coll.FieldNames() {
		f, ok := editable[name]
		if !ok || !editorKinds[f.Type] || f.Type == schema.Boolean {
			continue
		}
		out = append(out, editorField{
			Name:      relName + "__new." + name,
			Caption:   f.DisplayLabel(name),
			Kind:      f.Type,
			InputType: inputType(f.Type),
			Options:   f.Options,
		})
	}
	return true, out, nil
}
