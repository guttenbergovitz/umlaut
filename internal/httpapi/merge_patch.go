package httpapi

import (
	"mime"
	"net/http"
	"reflect"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// patchRecord applies a JSON Merge Patch (application/merge-patch+json, RFC 7396) to the draft (ADR 0076).
func (h *handler) patchRecord(w http.ResponseWriter, r *http.Request) {
	typ, id := r.PathValue("type"), r.PathValue("id")
	if !h.allowRecord(w, r, typ, id, identity.ActionUpdate) {
		return
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/merge-patch+json" {
		writeError(w, http.StatusUnsupportedMediaType, "send Content-Type application/merge-patch+json")
		return
	}
	var patch map[string]any
	if decErr := decodeBody(w, r, &patch); decErr != nil || patch == nil {
		writeError(w, http.StatusBadRequest, "body must be a JSON merge patch object")
		return
	}
	rules, err := h.fieldRules(r, typ)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not check permissions")
		return
	}
	badField, err := h.filterProtectedPatch(r, typ, id, rules, patch)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if badField != "" {
		writeError(w, http.StatusForbidden, "field "+badField+" cannot be changed by your role")
		return
	}
	wantRev, pinned, ok := ifMatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if pinned {
		ctx = content.ExpectRevision(ctx, wantRev)
	}
	rec, err := h.svc.MergePatch(ctx, typ, id, patch)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	h.writeRecord(w, r, rec)
}

// filterProtectedPatch removes role-protected keys from patch after checking the patch is not
// changing their stored values. Omitted protected fields then keep whatever value is current under
// the merge lock. Returns the field name when the patch tries to change one.
func (h *handler) filterProtectedPatch(r *http.Request, typ, id string, rules map[string]identity.FieldRule, patch map[string]any) (string, error) {
	hasProtected := false
	for f := range rules {
		if protectedField(rules, f) {
			hasProtected = true
			break
		}
	}
	if !hasProtected {
		return "", nil
	}
	stored, err := h.svc.Get(r.Context(), typ, id, false)
	if err != nil {
		return "", err
	}
	for f := range rules {
		if !protectedField(rules, f) {
			continue
		}
		got, sent := patch[f]
		if !sent {
			continue
		}
		want, has := stored.Data[f]
		if !has || !reflect.DeepEqual(got, want) {
			return f, nil
		}
		delete(patch, f)
	}
	return "", nil
}
