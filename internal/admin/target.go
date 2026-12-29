package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

// Errors that handlers return and fail maps to responses.
var (
	errUnknownType = errors.New("unknown content type")
	errNotAllowed  = errors.New("role may not do this")
	errNoRecord    = errors.New("no such record")
	errCSRF        = errors.New("csrf token refused")
	errMalformed   = errors.New("malformed form")
)

// target is a content type a request acts on, with the viewer's scope for that action and what the
// viewer may see of its fields.
type target struct {
	s     session
	typ   string
	coll  schema.Collection
	rules map[string]identity.FieldRule
	scope identity.Scope
}

// loadTarget loads a type and checks the viewer's scope for act. A scope of none is refused.
func (h *handler) loadTarget(ctx context.Context, s session, typ string, act identity.Action) (target, error) {
	coll, err := h.data.Type(typ)
	if errors.Is(err, content.ErrUnknownType) {
		return target{}, errUnknownType
	}
	if err != nil {
		return target{}, fmt.Errorf("load type %s: %w", typ, err)
	}
	scope, err := h.accounts.Scope(ctx, s.user, typ, act)
	if err != nil {
		return target{}, fmt.Errorf("scope of %s: %w", typ, err)
	}
	if scope == identity.ScopeNone {
		return target{}, errNotAllowed
	}
	rules, err := h.accounts.FieldRules(ctx, s.user, typ)
	if err != nil {
		return target{}, fmt.Errorf("field rules of %s: %w", typ, err)
	}
	rules, err = h.lockUnreadableRelations(ctx, s, coll, rules)
	if err != nil {
		return target{}, err
	}
	rules = markDeclaredReadOnly(coll, markMediaFilesReadOnly(typ, rules))
	return target{s: s, typ: typ, coll: coll, rules: rules, scope: scope}, nil
}

// lockUnreadableRelations makes a relation read-only when the viewer may not read its target type.
// The stored choices then stay as they are: an editable field would be cleared by a save that posts
// nothing for it.
func (h *handler) lockUnreadableRelations(ctx context.Context, s session, coll schema.Collection, rules map[string]identity.FieldRule) (map[string]identity.FieldRule, error) {
	out, cloned := rules, false
	for name, f := range coll.Fields {
		if rules[name] == identity.FieldHidden {
			continue
		}
		// A section with one reference the viewer cannot read is read-only as a whole (ADR 0060).
		for _, to := range f.Targets() {
			scope, err := h.accounts.Scope(ctx, s.user, to, identity.ActionRead)
			if err != nil {
				return nil, fmt.Errorf("scope of %s: %w", to, err)
			}
			if scope != identity.ScopeNone {
				continue
			}
			if !cloned {
				out, cloned = maps.Clone(rules), true
			}
			out[name] = identity.FieldReadOnly
			break
		}
	}
	return out, nil
}

// recordOf loads a record the viewer may act on. Under own scope, other people's records count as
// missing, so their existence is not revealed.
func (h *handler) recordOf(ctx context.Context, t target, id string) (content.Record, error) {
	rec, err := h.data.Get(ctx, t.typ, id, false)
	if errors.Is(err, content.ErrNotFound) {
		return content.Record{}, errNoRecord
	}
	if err != nil {
		return content.Record{}, fmt.Errorf("get %s: %w", id, err)
	}
	if t.scope == identity.ScopeOwn && rec.CreatedBy != t.s.user.ID {
		return content.Record{}, errNoRecord
	}
	return rec, nil
}

// canAct says whether the viewer may do act to a record of the target type. Under own scope the
// viewer must have created the record.
func (h *handler) canAct(ctx context.Context, t target, rec content.Record, act identity.Action) (bool, error) {
	scope, err := h.accounts.Scope(ctx, t.s.user, t.typ, act)
	if err != nil {
		return false, fmt.Errorf("%s scope of %s: %w", act, t.typ, err)
	}
	return scope == identity.ScopeAll || (scope == identity.ScopeOwn && rec.CreatedBy == t.s.user.ID), nil
}

// writeForm parses a form post and checks its CSRF token.
func (h *handler) writeForm(r *http.Request, s session) error {
	if err := r.ParseForm(); err != nil {
		return errMalformed
	}
	if err := h.accounts.VerifyCSRF(r.Context(), s.token, r.PostForm.Get("csrf_token")); err != nil {
		return errCSRF
	}
	return nil
}

// fail answers a request that could not be served. Client errors get a short answer; anything else
// is logged with its cause and answered with a plain internal error, so the cause stays out of the
// page.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, typ string, err error) {
	switch {
	case errors.Is(err, errUnknownType), errors.Is(err, errNoRecord):
		http.NotFound(w, r)
	case errors.Is(err, errNotAllowed):
		h.page(w, r, http.StatusForbidden, typ, typ, ui.Alert(ui.AlertProps{Message: "Your role may not do this with this type."}))
	case errors.Is(err, errCSRF):
		http.Error(w, "forbidden", http.StatusForbidden)
	case errors.Is(err, errMalformed):
		http.Error(w, "malformed form", http.StatusBadRequest)
	default:
		slog.ErrorContext(r.Context(), "admin request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// markDeclaredReadOnly locks the fields that the model declares read_only, for every role. A field
// hidden from the role stays hidden.
func markDeclaredReadOnly(coll schema.Collection, rules map[string]identity.FieldRule) map[string]identity.FieldRule {
	out := map[string]identity.FieldRule{}
	maps.Copy(out, rules)
	for name, f := range coll.Fields {
		if f.ReadOnly && out[name] != identity.FieldHidden {
			out[name] = identity.FieldReadOnly
		}
	}
	return out
}

// mediaFileFields are the fields the upload sets. The editor shows them read-only; a save keeps the
// stored values (ADR 0049).
var mediaFileFields = []string{"filename", "mime", "bytes", "width", "height"}

// markMediaFilesReadOnly makes the upload's fields read-only for the media type. A hidden field stays
// hidden.
func markMediaFilesReadOnly(typ string, rules map[string]identity.FieldRule) map[string]identity.FieldRule {
	if typ != schema.MediaType {
		return rules
	}
	out := maps.Clone(rules)
	if out == nil {
		out = map[string]identity.FieldRule{}
	}
	for _, name := range mediaFileFields {
		if out[name] != identity.FieldHidden {
			out[name] = identity.FieldReadOnly
		}
	}
	return out
}
