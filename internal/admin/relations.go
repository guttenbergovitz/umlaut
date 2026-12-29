package admin

import (
	"context"
	"encoding/json"
	"errors"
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
	// Draft marks a chosen record that visitors cannot see (ADR 0079).
	Draft bool
}

// relationView is one relation field of the record form. A read-only relation lists its stored
// choices as text. An editable one offers a picker that keeps them, so saving cannot drop them.
type relationView struct {
	Name     string
	Caption  string
	Multiple bool
	ReadOnly bool
	// Picks are the chosen records, in their stored order.
	Picks  []pick
	Errors []string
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

// chosen names the chosen records of a type for the viewer, in the order of ids. A record the viewer
// may not read shows its ID and no mark, so nothing tells whether it exists.
func (h *handler) chosen(ctx context.Context, s session, typ string, ids []string) ([]pick, error) {
	out := make([]pick, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			out = append(out, pick{ID: id, Label: id, Selected: true})
		}
	}
	tgt, err := h.loadTarget(ctx, s, typ, identity.ActionRead)
	if errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for i := range out {
		rec, err := h.recordOf(ctx, tgt, out[i].ID)
		if errors.Is(err, errNoRecord) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[i].Label, out[i].Draft = label(tgt.coll, rec, tgt.rules), !rec.Published
	}
	return out, nil
}

// relationViews builds the relation fields of a form. selected holds the choices to show for each
// field; search holds the search text typed for each field.
func (h *handler) relationViews(ctx context.Context, s session, coll schema.Collection, rules map[string]identity.FieldRule, selected map[string][]string) ([]relationView, error) {
	fields := relationFields(coll, rules)
	var out []relationView
	for _, name := range coll.FieldNames() {
		f, ok := fields[name]
		if !ok {
			continue
		}
		rv, err := h.picker(ctx, s, name, name, f, rules[name] == identity.FieldReadOnly, selected[name])
		if err != nil {
			return nil, err
		}
		out = append(out, rv)
	}
	return out, nil
}

// picker builds one reference field of a form: the field named name, shown under its label or
// caption, with sel chosen.
func (h *handler) picker(ctx context.Context, s session, name, caption string, f schema.Field, readOnly bool, sel []string) (relationView, error) {
	rv := relationView{Name: name, Caption: required(f.DisplayLabel(caption), f), Multiple: f.Multiple, ReadOnly: readOnly, Target: f.Target()}
	// The admin script narrows the library and the upload dialog by these suffixes.
	switch {
	case len(f.Accept) > 0:
		rv.Target += ":accept:" + strings.Join(f.Accept, ",")
	case f.Type == schema.Image:
		rv.Target += ":image"
	}
	if f.Filter != nil {
		if b, err := json.Marshal(f.Filter); err == nil {
			rv.FilterJSON = string(b)
		}
	}
	if !rv.ReadOnly {
		switch _, err := h.loadTarget(ctx, s, f.Target(), identity.ActionRead); {
		case errors.Is(err, errNotAllowed) || errors.Is(err, errUnknownType):
			// The viewer cannot choose from this type, so the stored choices stay as they are.
			rv.ReadOnly = true
		case err != nil:
			return rv, err
		default:
			if rv.CanCreate, rv.NewFields, err = h.newRelatedFields(ctx, s, name, f.Target()); err != nil {
				return rv, err
			}
		}
	}
	// The script searches for new choices itself; the page needs names for the chosen ones only.
	picks, err := h.chosen(ctx, s, f.Target(), sel)
	rv.Picks = picks
	return rv, err
}

// sectionPickers gives every reference sub-field of the groups and blocks on the form its picker.
// A record is created from inside a section through the script's side panel, not by posting the form.
func (h *handler) sectionPickers(ctx context.Context, s session, v *editorView) error {
	for _, sv := range v.Structured {
		for _, e := range sv.Entries {
			for i := range e.Fields {
				f := &e.Fields[i]
				if f.Ref == nil {
					continue
				}
				rv, err := h.picker(ctx, s, f.Name, f.Caption, *f.Ref, f.ReadOnly, strings.Split(f.Value, "\n"))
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

// formRelations builds the relation and menu fields of a form from what was posted and what is stored, and
// attaches the save errors that name them.
func (h *handler) formRelations(ctx context.Context, s session, t target, v *editorView, posted, stored map[string]any, verr *content.ValidationError) ([]relationView, error) {
	if err := h.sectionPickers(ctx, s, v); err != nil {
		return nil, err
	}
	menus, err := h.menuViews(ctx, s, t, posted, stored, verr)
	if err != nil {
		return nil, err
	}
	v.Menus = menus
	rels, err := h.relationViews(ctx, s, t.coll, t.rules, relationSelection(t.coll, t.rules, posted, stored))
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
