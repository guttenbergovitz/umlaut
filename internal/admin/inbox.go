package admin

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/forms"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// WithForms adds an inbox for the submissions of each form (ADR 0059).
func WithForms(set *forms.Set, store forms.Store) Option {
	return func(h *handler) { h.forms, h.submissions = set, store }
}

// inboxActions are what can be done with submissions, and so what a role can be granted on a form.
var inboxActions = []identity.Action{identity.ActionRead, identity.ActionUpdate, identity.ActionDelete}

func (h *handler) formKeys() []string {
	if h.forms == nil {
		return nil
	}
	return h.forms.Keys()
}

// grantable says what a role can be granted on a name: a content type, or a form.
func (h *handler) grantable(name string) (schema.Collection, []identity.Action, error) {
	if h.forms != nil {
		if _, ok := h.forms.Get(name); ok {
			return schema.Collection{}, inboxActions, nil
		}
	}
	coll, err := h.data.Type(name)
	return coll, roleActions, err
}

// mayInbox says whether the user was granted the action on a form. Built-in read rights to content
// do not count: submissions are personal data.
func (h *handler) mayInbox(ctx context.Context, u identity.User, key string, act identity.Action) (bool, error) {
	scope, err := h.accounts.GrantedScope(ctx, u, key, act)
	if err != nil {
		return false, fmt.Errorf("%s scope of form %s: %w", act, key, err)
	}
	// Nobody owns a submission, so an own scope reaches none.
	return scope == identity.ScopeAll, nil
}

func (h *handler) formLinks(ctx context.Context, u identity.User, active string) ([]ui.NavLink, error) {
	var out []ui.NavLink
	for _, key := range h.formKeys() {
		ok, err := h.mayInbox(ctx, u, key, identity.ActionRead)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, ui.NavLink{Label: schema.DisplayName("", key), Href: inboxPath(url.PathEscape(key)) + "/submissions", Icon: "inbox", Active: active == "form:"+key})
		}
	}
	return out, nil
}

// inboxPath is where the inbox of a form lives. It sits a level deeper than the pages of content
// types, so the two cannot claim one address.
func inboxPath(key string) string { return "/admin/inbox/" + key }

// openInbox checks the right and returns the form and its submissions within retention.
func (h *handler) openInbox(w http.ResponseWriter, r *http.Request) (forms.Form, []forms.Submission, bool) {
	ctx, s := r.Context(), sessionFrom(r.Context())
	form, ok := h.forms.Get(r.PathValue("key"))
	if !ok {
		http.NotFound(w, r)
		return form, nil, false
	}
	may, err := h.mayInbox(ctx, s.user, form.Key, identity.ActionRead)
	if err == nil && !may {
		err = errNotAllowed
	}
	if err != nil {
		h.fail(w, r, "", err)
		return form, nil, false
	}
	// Retention holds on reading too, not only when the next submission arrives.
	err = h.submissions.Purge(ctx, form.Key, time.Now().UTC().AddDate(0, 0, -form.RetentionDays))
	var list []forms.Submission
	if err == nil {
		list, err = h.submissions.List(ctx, form.Key)
	}
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("submissions of %s: %w", form.Key, err))
		return form, nil, false
	}
	return form, list, true
}

type inboxView struct {
	Path, Title, CSRF     string
	CanUpdate, CanDelete  bool
	RetentionDays, Unread int
	Rows                  []inboxRow
	// What the form asks for, as declared, and where it is sent.
	Definition       schemaType
	Source, Endpoint string
}

type inboxRow struct {
	ID, Summary string
	At          time.Time
	Read        bool
	Values      []inboxValue
}

type inboxValue struct{ Label, Value string }

// answer renders one submitted value as text.
func answer(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "yes"
		}
		return "no"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		parts := make([]string, len(x))
		for i := range x {
			parts[i] = answer(x[i])
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(x)
	}
}

// fieldsOf lists the declared fields, then any a past definition had and a submission still holds.
func fieldsOf(form forms.Form, list []forms.Submission) []string {
	names := form.Fields.FieldNames()
	var old []string
	for _, sub := range list {
		for name := range sub.Data {
			if _, declared := form.Fields.Fields[name]; !declared && !slices.Contains(old, name) {
				old = append(old, name)
			}
		}
	}
	slices.Sort(old)
	return append(names, old...)
}

func (h *handler) inbox(w http.ResponseWriter, r *http.Request) {
	form, list, ok := h.openInbox(w, r)
	if !ok {
		return
	}
	ctx, s := r.Context(), sessionFrom(r.Context())
	v := inboxView{Path: inboxPath(form.Key), Title: schema.DisplayName("", form.Key), CSRF: s.csrf, RetentionDays: form.RetentionDays,
		Definition: formDefinition(form), Source: form.Source, Endpoint: "/api/v1/forms/" + form.Key + "/submissions"}
	var err error
	if v.CanUpdate, err = h.mayInbox(ctx, s.user, form.Key, identity.ActionUpdate); err == nil {
		v.CanDelete, err = h.mayInbox(ctx, s.user, form.Key, identity.ActionDelete)
	}
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	names := fieldsOf(form, list)
	for _, sub := range list {
		row := inboxRow{ID: sub.ID, At: sub.CreatedAt, Read: sub.Read}
		for _, name := range names {
			label := form.Fields.Fields[name].Label
			if label == "" {
				label = name
			}
			value := answer(sub.Data[name])
			if row.Summary == "" {
				row.Summary = value
			}
			row.Values = append(row.Values, inboxValue{label, value})
		}
		if !sub.Read {
			v.Unread++
		}
		v.Rows = append(v.Rows, row)
	}
	h.page(w, r, http.StatusOK, form.Key, "form:"+form.Key, inboxBody(v))
}

// cell keeps a spreadsheet from running a visitor's text as a formula.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (h *handler) exportSubmissions(w http.ResponseWriter, r *http.Request) {
	form, list, ok := h.openInbox(w, r)
	if !ok {
		return
	}
	if !h.recordInbox(w, r, "form.export", form.Key) {
		return
	}
	names := fieldsOf(form, list)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+form.Key+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	out := csv.NewWriter(w)
	_ = out.Write(append([]string{"received", "read"}, names...))
	for _, sub := range list {
		row := []string{sub.CreatedAt.Format(time.RFC3339), answer(sub.Read)}
		for _, name := range names {
			row = append(row, cell(answer(sub.Data[name])))
		}
		_ = out.Write(row)
	}
	out.Flush()
	if err := out.Error(); err != nil {
		slog.ErrorContext(r.Context(), "export submissions", "form", form.Key, "err", err)
	}
}

// recordInbox writes who did what with submissions to the audit log; without it, nothing is done.
func (h *handler) recordInbox(w http.ResponseWriter, r *http.Request, action, target string) bool {
	err := h.accounts.Record(r.Context(), identity.AuditEvent{Actor: sessionFrom(r.Context()).user.Login, Action: action, Target: target})
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("audit %s: %w", action, err))
	}
	return err == nil
}

// changeSubmission marks one submission read or unread, or deletes it.
func (h *handler) changeSubmission(w http.ResponseWriter, r *http.Request) {
	ctx, s := r.Context(), sessionFrom(r.Context())
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, "", err)
		return
	}
	form, ok := h.forms.Get(r.PathValue("key"))
	op, id := r.PathValue("op"), r.PathValue("id")
	act := map[string]identity.Action{"read": identity.ActionUpdate, "unread": identity.ActionUpdate, "delete": identity.ActionDelete}[op]
	if !ok || act == "" {
		http.NotFound(w, r)
		return
	}
	may, err := h.mayInbox(ctx, s.user, form.Key, act)
	if err == nil && !may {
		err = errNotAllowed
	}
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	if !h.recordInbox(w, r, "form."+op, form.Key+"/"+id) {
		return
	}
	if op == "delete" {
		err = h.submissions.Delete(ctx, form.Key, id)
	} else {
		err = h.submissions.SetRead(ctx, form.Key, id, op == "read")
	}
	if errors.Is(err, forms.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, "", fmt.Errorf("%s submission: %w", op, err))
		return
	}
	http.Redirect(w, r, inboxPath(form.Key)+"/submissions", http.StatusSeeOther)
}

// formDefinition describes a form's fields. The fields were loaded from a rebuilt model, so only the
// form's own source is what its author wrote.
func formDefinition(form forms.Form) schemaType {
	t := describeType(form.Key, form.Fields)
	t.Source = ""
	return t
}
