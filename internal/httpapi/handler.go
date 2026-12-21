// Package httpapi serves the content API described by contracts/api (ADR 0002).
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// maxBodyBytes caps the size of a request body.
const maxBodyBytes = 1 << 20

// NewHandler returns the API. Reads are public and show only published records. Writes,
// and reads that include drafts, need the admin token as a bearer credential. With an
// empty token, no caller is an admin.
func NewHandler(svc *content.Service, adminToken string) http.Handler {
	h := &handler{svc: svc, adminToken: adminToken}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/{type}", h.list)
	mux.HandleFunc("POST /api/v1/{type}", h.create)
	mux.HandleFunc("GET /api/v1/{type}/{id}", h.get)
	mux.HandleFunc("PUT /api/v1/{type}/{id}", h.update)
	mux.HandleFunc("POST /api/v1/{type}/{id}/publish", h.publish)
	mux.HandleFunc("POST /api/v1/{type}/{id}/unpublish", h.unpublish)
	mux.HandleFunc("POST /api/v1/{type}/{id}/discard", h.discard)
	mux.HandleFunc("GET /api/v1/{type}/{id}/revisions", h.revisions)
	mux.HandleFunc("POST /api/v1/{type}/{id}/revisions/{seq}/restore", h.restore)
	return mux
}

type handler struct {
	svc        *content.Service
	adminToken string
}

type recordJSON struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Published bool           `json:"published"`
	Data      map[string]any `json:"data"`
}

type fieldProblem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (h *handler) isAdmin(r *http.Request) bool {
	if h.adminToken == "" {
		return false
	}
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(got), []byte(h.adminToken)) == 1
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	q, problems := parseListQuery(r)
	if len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	page, err := h.svc.ListPage(r.Context(), r.PathValue("type"), !h.isAdmin(r), q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]recordJSON, 0, len(page.Items))
	for _, rec := range page.Items {
		out = append(out, toJSON(rec))
	}
	var next any // null on the last page
	if page.NextCursor != "" {
		next = page.NextCursor
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next_cursor": next})
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	rec, err := h.svc.Get(r.Context(), r.PathValue("type"), r.PathValue("id"), !h.isAdmin(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	rec, err := h.svc.Create(r.Context(), r.PathValue("type"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toJSON(rec))
}

func (h *handler) publish(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	rec, err := h.svc.Publish(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	var data map[string]any
	if err := decodeBody(w, r, &data); err != nil {
		writeError(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	rec, err := h.svc.Update(r.Context(), r.PathValue("type"), r.PathValue("id"), data)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) unpublish(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	rec, err := h.svc.Unpublish(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func (h *handler) discard(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	rec, err := h.svc.Discard(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

// revisionJSON is one entry of a record's history (ADR 0011).
type revisionJSON struct {
	Seq         int            `json:"seq"`
	Published   bool           `json:"published"`
	Publication bool           `json:"publication"`
	CreatedAt   string         `json:"created_at"`
	Data        map[string]any `json:"data"`
}

func (h *handler) revisions(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	revs, err := h.svc.Revisions(r.Context(), r.PathValue("type"), r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]revisionJSON, 0, len(revs))
	for _, rv := range revs {
		out = append(out, revisionJSON{
			Seq: rv.Seq, Published: rv.Published, Publication: rv.Publication,
			CreatedAt: rv.CreatedAt.Format(time.RFC3339Nano), Data: rv.Data,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *handler) restore(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	seq, err := strconv.Atoi(r.PathValue("seq"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	rec, err := h.svc.Restore(r.Context(), r.PathValue("type"), r.PathValue("id"), seq)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(rec))
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	return json.NewDecoder(r.Body).Decode(v)
}

func toJSON(rec content.Record) recordJSON {
	return recordJSON{ID: rec.ID, Type: rec.Type, Published: rec.Published, Data: rec.Data}
}

func writeServiceError(w http.ResponseWriter, err error) {
	var verr *content.ValidationError
	var qerr *content.QueryError
	switch {
	case errors.As(err, &verr):
		writeProblems(w, toProblems(verr.Errors))
	case errors.As(err, &qerr):
		writeProblems(w, toProblems(qerr.Errors))
	case errors.Is(err, content.ErrUnknownType):
		writeError(w, http.StatusNotFound, "unknown content type")
	case errors.Is(err, content.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, content.ErrNoPublishedRevision):
		writeError(w, http.StatusConflict, content.ErrNoPublishedRevision.Error())
	default:
		// The cause is not sent to the caller; it may name internal details.
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func toProblems(errs []schema.FieldError) []fieldProblem {
	out := make([]fieldProblem, 0, len(errs))
	for _, fe := range errs {
		out = append(out, fieldProblem(fe))
	}
	return out
}

// writeProblems answers 400 with each problem with a field. The error names the kind of
// problem: a list query or a record.
func writeProblems(w http.ResponseWriter, problems []fieldProblem) {
	msg := "invalid record"
	if len(problems) > 0 && (problems[0].Field == "limit" || problems[0].Field == "sort" ||
		problems[0].Field == "query" || strings.HasPrefix(problems[0].Field, "filter[") || problems[0].Field == "cursor") {
		msg = "invalid query"
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg, "fields": problems})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
