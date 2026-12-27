package admin

import (
	"net/http"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// typeRoutes serves the pages of content types. They are matched by hand, not as ServeMux
// patterns: a type page /admin/{type}/new would overlap the assets prefix at /admin/assets/new,
// and ServeMux refuses overlapping patterns.
//
//	GET  /admin/{type}          records list
//	GET  /admin/{type}/new      new record form
//	POST /admin/{type}/new      create
//	GET  /admin/{type}/{id}     record form
//	POST /admin/{type}/{id}     update
//	POST /admin/{type}/{id}/publish     publish
//	POST /admin/{type}/{id}/unpublish   unpublish
//	POST /admin/{type}/{id}/discard     discard changes since the last publish
//	GET  /admin/{type}/trash            trashed records
//	POST /admin/{type}/{id}/trash       move record to trash (soft delete)
//	POST /admin/{type}/{id}/untrash     restore trashed record as draft
//	POST /admin/{type}/{id}/delete      delete
//	POST /admin/{type}/bulk             one action on selected records, with a report
//	POST /admin/{type}/{id}/edit        entry operation on a saved record's form, unsaved
//	POST /admin/{type}/new/edit         entry operation on the new-record form, unsaved
//	GET  /admin/{type}/{id}/revisions   revision history
//	POST /admin/{type}/{id}/restore     restore a saved version
//	POST /admin/{type}/{id}/review      ask for review, approve or reject
func (h *handler) typeRoutes(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/"), "/"), "/")
	if len(parts) == 0 || parts[0] == "" || len(parts) > 3 {
		http.NotFound(w, r)
		return
	}
	r.SetPathValue("type", parts[0])
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		h.requireSession(h.records)(w, r)
	case len(parts) == 2 && parts[1] == "trash" && r.Method == http.MethodGet:
		h.requireSession(h.trashPage)(w, r)
	case len(parts) == 2 && parts[1] == "new" && r.Method == http.MethodGet:
		h.requireSession(h.newRecordForm)(w, r)
	case len(parts) == 2 && parts[1] == "new" && r.Method == http.MethodPost:
		h.requireSession(h.createRecord)(w, r)
	case len(parts) == 3 && parts[1] == "new" && parts[2] == "edit" && r.Method == http.MethodPost:
		h.requireSession(h.editorOperation)(w, r)
	case len(parts) == 3 && parts[2] == "edit" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.editorOperation)(w, r)
	case len(parts) == 2 && parts[1] == "bulk" && r.Method == http.MethodPost:
		h.requireSession(h.bulkAction)(w, r)
	case len(parts) == 3 && parts[2] == "publish" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.publishRecord)(w, r)
	case len(parts) == 3 && parts[2] == "unpublish" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.unpublishRecord)(w, r)
	case len(parts) == 3 && parts[2] == "review" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.reviewRecord)(w, r)
	case len(parts) == 3 && parts[2] == "discard" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.discardRecord)(w, r)
	case len(parts) == 3 && parts[2] == "revisions" && r.Method == http.MethodGet:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.revisionsPage)(w, r)
	case len(parts) == 3 && parts[2] == "restore" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.restoreRevision)(w, r)
	case len(parts) == 3 && parts[2] == "trash" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.trashRecord)(w, r)
	case len(parts) == 3 && parts[2] == "untrash" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.untrashRecord)(w, r)
	case len(parts) == 3 && parts[2] == "delete" && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.deleteRecord)(w, r)
	case len(parts) == 2 && r.Method == http.MethodGet:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.recordForm)(w, r)
	case len(parts) == 2 && r.Method == http.MethodPost:
		r.SetPathValue("id", parts[1])
		h.requireSession(h.updateRecord)(w, r)
	case len(parts) == 3 && parts[0] == schema.MediaType && r.Method == http.MethodGet && h.media != nil:
		// Editor preview of a media file (ADR 0029). Registered here, not in the mux: a /admin/media/{id}/{file}
		// pattern would conflict with /admin/{type}/drawer/new.
		r.SetPathValue("id", parts[1])
		r.SetPathValue("file", parts[2])
		h.requireSession(h.mediaFile)(w, r)
	default:
		http.NotFound(w, r)
	}
}
