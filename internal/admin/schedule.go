package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

type scheduleContent interface {
	SetSchedule(ctx context.Context, typ, id string, publishAt, expireAt *time.Time, expectedVersion int64) (content.Record, error)
	CancelSchedule(ctx context.Context, typ, id string, expectedVersion int64) (content.Record, error)
}

type schedulePanelView struct {
	Heading     string
	RecordHref  string
	PostHref    string
	CancelHref  string
	Alert       string
	PublishAt   string
	ExpireAt    string
	ScheduleVer string
	HasSchedule bool
	PinnedLabel string
	PendingPub  string
	PendingExp  string
	Failure     string
	CanPublish  bool
}

func (h *handler) schedulePage(w http.ResponseWriter, r *http.Request, typ, id, alert string, status int) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	t, err := h.loadTarget(ctx, s, typ, identity.ActionPublish)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(ctx, t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	v := buildScheduleView(typ, id, rec)
	v.Alert = alert
	if alert != "" {
		// Keep what the editor typed on validation errors.
		v.PublishAt = r.FormValue("publish_at")
		v.ExpireAt = r.FormValue("expire_at")
	}
	h.page(w, r, status, "Schedule", typ, scheduleBody(v, s.csrf))
}

func buildScheduleView(typ, id string, rec content.Record) schedulePanelView {
	recordHref := "/admin/" + typ + "/" + id
	v := schedulePanelView{
		Heading: "Schedule publication and expiry", RecordHref: recordHref,
		PostHref: "/admin/records/" + id + "/schedule", CancelHref: "/admin/records/" + id + "/schedule/cancel",
		CanPublish: true,
	}
	if rec.Schedule != nil {
		v.ScheduleVer = strconv.FormatInt(rec.Schedule.Version, 10)
		v.PinnedLabel = strconv.Itoa(rec.Schedule.PinnedSeq)
		v.Failure = rec.Schedule.Failure
		if rec.Schedule.PublishAt != nil {
			v.PendingPub = rec.Schedule.PublishAt.UTC().Format(time.RFC3339)
			v.PublishAt = v.PendingPub
		}
		if rec.Schedule.ExpireAt != nil {
			v.PendingExp = rec.Schedule.ExpireAt.UTC().Format(time.RFC3339)
			v.ExpireAt = v.PendingExp
		}
		v.HasSchedule = v.PendingPub != "" || v.PendingExp != ""
	}
	return v
}

func (h *handler) setSchedule(w http.ResponseWriter, r *http.Request, typ, id string) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	sc, ok := h.data.(scheduleContent)
	if !ok {
		h.fail(w, r, typ, errors.New("this store cannot schedule publication"))
		return
	}
	if _, err := h.loadTarget(ctx, s, typ, identity.ActionPublish); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	expectedVer := int64(-1)
	if raw := strings.TrimSpace(r.PostForm.Get("schedule_version")); raw != "" {
		v, convErr := strconv.ParseInt(raw, 10, 64)
		if convErr != nil {
			h.schedulePage(w, r, typ, id, "schedule_version must be a number.", http.StatusBadRequest)
			return
		}
		expectedVer = v
	}
	pubAt, pubErr := parsePanelScheduleTime("publish_at", r.PostForm.Get("publish_at"))
	if pubErr != nil {
		h.schedulePage(w, r, typ, id, pubErr.Error(), http.StatusBadRequest)
		return
	}
	expAt, expErr := parsePanelScheduleTime("expire_at", r.PostForm.Get("expire_at"))
	if expErr != nil {
		h.schedulePage(w, r, typ, id, expErr.Error(), http.StatusBadRequest)
		return
	}
	if pubAt == nil && expAt == nil {
		h.schedulePage(w, r, typ, id, "Set publish_at or expire_at (UTC RFC 3339), or use Cancel schedule.", http.StatusBadRequest)
		return
	}
	rec, err := sc.SetSchedule(ctx, typ, id, pubAt, expAt, expectedVer)
	if err != nil {
		msg := err.Error()
		var verr *content.ValidationError
		switch {
		case errors.As(err, &verr):
			parts := make([]string, 0, len(verr.Errors))
			for _, fe := range verr.Errors {
				parts = append(parts, fe.Field+": "+fe.Message)
			}
			msg = strings.Join(parts, "; ")
		case errors.Is(err, content.ErrNotApproved):
			msg = "The pinned draft must be approved before publication can be scheduled (ADR 0073)."
		case errors.Is(err, content.ErrScheduleVersionMismatch), errors.Is(err, content.ErrRevisionMismatch):
			msg = "The record or its schedule changed since you opened this page. Reload and check the current schedule before saving again."
		}
		h.schedulePage(w, r, typ, id, msg, http.StatusBadRequest)
		return
	}
	h.recordScheduleAudit(r, s.user.Login, "record.schedule", typ, id, fmt.Sprintf("publish_at=%s expire_at=%s schedule_version=%d", formatAuditTime(rec.Schedule.PublishAt), formatAuditTime(rec.Schedule.ExpireAt), rec.Schedule.Version))
	http.Redirect(w, r, "/admin/records/"+id+"/schedule", http.StatusSeeOther)
}

func (h *handler) cancelSchedule(w http.ResponseWriter, r *http.Request, typ, id string) {
	ctx := r.Context()
	s := sessionFrom(ctx)
	if err := h.writeForm(r, s); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	sc, ok := h.data.(scheduleContent)
	if !ok {
		h.fail(w, r, typ, errors.New("this store cannot schedule publication"))
		return
	}
	if _, err := h.loadTarget(ctx, s, typ, identity.ActionPublish); err != nil {
		h.fail(w, r, typ, err)
		return
	}
	expectedVer := int64(-1)
	if raw := strings.TrimSpace(r.PostForm.Get("schedule_version")); raw != "" {
		v, convErr := strconv.ParseInt(raw, 10, 64)
		if convErr != nil {
			h.schedulePage(w, r, typ, id, "schedule_version must be a number.", http.StatusBadRequest)
			return
		}
		expectedVer = v
	}
	rec, err := sc.CancelSchedule(ctx, typ, id, expectedVer)
	if err != nil {
		h.schedulePage(w, r, typ, id, err.Error(), http.StatusBadRequest)
		return
	}
	ver := int64(0)
	if rec.Schedule != nil {
		ver = rec.Schedule.Version
	}
	h.recordScheduleAudit(r, s.user.Login, "record.schedule.cancel", typ, id, fmt.Sprintf("schedule_version=%d", ver))
	http.Redirect(w, r, "/admin/records/"+id+"/schedule", http.StatusSeeOther)
}

func (h *handler) recordScheduleAudit(r *http.Request, actor, action, typ, id, detail string) {
	_ = h.accounts.Record(r.Context(), identity.AuditEvent{Actor: actor, Action: action, Target: typ + "/" + id, Detail: detail})
}

func parsePanelScheduleTime(field, raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("%s must be a UTC RFC 3339 timestamp, for example 2026-12-28T15:00:00Z", field)
	}
	utc := t.UTC()
	return &utc, nil
}

func formatAuditTime(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format(time.RFC3339)
}
