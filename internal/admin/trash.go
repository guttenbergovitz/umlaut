package admin

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/ui"
)

type trashRow struct {
	ID            string
	Label         string
	DeletedAt     time.Time
	RestoreAction string
	PurgeAction   string
}

type trashView struct {
	Title     string
	Type      string
	CSRF      string
	CanDelete bool
	Rows      []trashRow
}

func (h *handler) trashPage(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ := r.PathValue("type")
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionRead)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	recs, err := h.data.ListTrash(r.Context(), typ)
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("list trash %s: %w", typ, err))
		return
	}
	delScope, err := h.accounts.Scope(r.Context(), s.user, typ, identity.ActionDelete)
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("delete scope of %s: %w", typ, err))
		return
	}
	v := trashView{Type: typ, CSRF: s.csrf, CanDelete: delScope != identity.ScopeNone}
	for _, rec := range recs {
		if t.scope == identity.ScopeOwn && rec.CreatedBy != s.user.ID {
			continue
		}
		var deletedAt time.Time
		if rec.DeletedAt != nil {
			deletedAt = rec.DeletedAt.UTC()
		}
		v.Rows = append(v.Rows, trashRow{
			ID:            rec.ID,
			Label:         label(t.coll, rec, t.rules),
			DeletedAt:     deletedAt,
			RestoreAction: "/admin/" + typ + "/" + rec.ID + "/untrash",
			PurgeAction:   "/admin/" + typ + "/" + rec.ID + "/delete",
		})
	}
	v.Title = h.typeName(typ)
	h.page(w, r, http.StatusOK, typ, v.Title+" · Trash", trashBody(v))
}

func (h *handler) trashRecord(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionDelete)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if _, err = h.recordOf(r.Context(), t, id); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	_, err = h.data.Trash(r.Context(), typ, id)
	var blocked *content.ReferencedError
	if errors.As(err, &blocked) {
		h.page(w, r, http.StatusConflict, typ, typ, ui.Alert(ui.AlertProps{Message: blockerMessage(blocked)}))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("trash %s/%s: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/trash", http.StatusSeeOther)
}

func (h *handler) untrashRecord(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	typ, id := r.PathValue("type"), r.PathValue("id")
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionDelete)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	if _, err = h.recordOf(r.Context(), t, id); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	_, err = h.data.RestoreFromTrash(r.Context(), typ, id)
	var verr *content.ValidationError
	if errors.As(err, &verr) {
		h.page(w, r, http.StatusUnprocessableEntity, typ, typ, ui.Alert(ui.AlertProps{Message: verr.Error()}))
		return
	}
	if err != nil {
		h.fail(w, r, typ, fmt.Errorf("restore %s/%s from trash: %w", typ, id, err))
		return
	}
	http.Redirect(w, r, "/admin/"+typ+"/"+id, http.StatusSeeOther)
}
