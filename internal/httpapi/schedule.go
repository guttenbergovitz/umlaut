package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

type scheduleJSON struct {
	PublishAt       *string `json:"publish_at"`
	ExpireAt        *string `json:"expire_at"`
	PinnedRevision  int     `json:"pinned_revision"`
	ScheduleVersion int64   `json:"schedule_version"`
	Failure         string  `json:"failure,omitempty"`
}

func scheduleToJSON(sc *content.Schedule) *scheduleJSON {
	if sc == nil || (sc.PublishAt == nil && sc.ExpireAt == nil && sc.Failure == "") {
		return nil
	}
	out := &scheduleJSON{
		PublishAt: formatTimePtr(sc.PublishAt), ExpireAt: formatTimePtr(sc.ExpireAt),
		PinnedRevision: sc.PinnedSeq, ScheduleVersion: sc.Version, Failure: sc.Failure,
	}
	return out
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

type scheduleInputJSON struct {
	PublishAt       *string `json:"publish_at"`
	ExpireAt        *string `json:"expire_at"`
	ScheduleVersion *int64  `json:"schedule_version"`
}

func parseTimeInput(field string, raw *string) (*time.Time, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *raw)
	if err != nil {
		return nil, &content.ValidationError{Errors: []schema.FieldError{{Field: field, Message: "must be an RFC 3339 timestamp (UTC, e.g. 2026-12-28T15:00:00Z)"}}}
	}
	utc := t.UTC()
	return &utc, nil
}

func (h *handler) putSchedule(w http.ResponseWriter, r *http.Request) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionPublish) {
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	var body scheduleInputJSON
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	pubAt, pubErr := parseTimeInput("publish_at", body.PublishAt)
	if pubErr != nil {
		writeServiceError(w, pubErr)
		return
	}
	expAt, expErr := parseTimeInput("expire_at", body.ExpireAt)
	if expErr != nil {
		writeServiceError(w, expErr)
		return
	}
	expectedVer := int64(-1)
	if body.ScheduleVersion != nil {
		expectedVer = *body.ScheduleVersion
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(ctx, wantRev)
	}
	rec, err := h.svc.SetSchedule(ctx, typ, id, pubAt, expAt, expectedVer)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
}

func (h *handler) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionPublish) {
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	expectedVer := int64(-1)
	if raw := r.URL.Query().Get("schedule_version"); raw != "" {
		v, convErr := strconv.ParseInt(raw, 10, 64)
		if convErr != nil {
			writeError(w, http.StatusBadRequest, "schedule_version must be an integer")
			return
		}
		expectedVer = v
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(ctx, wantRev)
	}
	rec, err := h.svc.CancelSchedule(ctx, typ, id, expectedVer)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
}
