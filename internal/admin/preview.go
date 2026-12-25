package admin

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/preview"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// previewLinkTTL is how long the preview link on an editor page stays valid. The page is re-rendered
// on each visit, so a short life is enough.
const previewLinkTTL = time.Hour

// WithPreview turns on the "Preview draft" link of a draft record (ADR 0053). The secret must be the
// one the API signs previews with (UMLAUT_PREVIEW_SECRET). Without it no link is shown.
func WithPreview(secret []byte) Option {
	return func(h *handler) { h.previewSecret = secret }
}

// WithPreviewURL sets the site address drafts open at, for types that declare none (ADR 0058).
func WithPreviewURL(template string) Option {
	return func(h *handler) { h.previewURL = template }
}

// siteTemplate is the address the drafts of a type open at, or "".
func (h *handler) siteTemplate(coll schema.Collection) string {
	if coll.PreviewURL != "" {
		return coll.PreviewURL
	}
	return h.previewURL
}

// previewHref returns where the preview link of a record leads: the site when an address is
// configured, else the API route that serves the draft. It is "" when previews are off or there is
// no unpublished draft to see.
func (h *handler) previewHref(coll schema.Collection, typ, id string, rec content.Record) string {
	if len(h.previewSecret) == 0 || rec.DeletedAt != nil || (rec.Published && !unpublishedChanges(rec)) {
		return ""
	}
	if h.siteTemplate(coll) != "" {
		return "/admin/records/" + id + "/site-preview"
	}
	tok, err := preview.Sign(h.previewSecret, typ, id, time.Now().Add(previewLinkTTL))
	if err != nil {
		return ""
	}
	return "/api/v1/" + typ + "/" + id + "/preview?token=" + tok
}

// sitePreview mints a token when the editor follows the link and sends the browser to the site.
func (h *handler) sitePreview(w http.ResponseWriter, r *http.Request, typ, id string) {
	s := sessionFrom(r.Context())
	t, err := h.loadTarget(r.Context(), s, typ, identity.ActionRead)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	rec, err := h.recordOf(r.Context(), t, id)
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	template := h.siteTemplate(t.coll)
	if len(h.previewSecret) == 0 || template == "" || rec.DeletedAt != nil {
		http.NotFound(w, r)
		return
	}
	tok, err := preview.Sign(h.previewSecret, typ, id, time.Now().Add(previewLinkTTL))
	if err != nil {
		h.fail(w, r, typ, err)
		return
	}
	locale := r.URL.Query().Get("locale")
	if h.data.Translatable(typ, locale) != nil {
		locale = ""
	}
	to := strings.NewReplacer(
		"{token}", url.QueryEscape(tok), "{type}", url.QueryEscape(typ),
		"{id}", url.QueryEscape(id), "{locale}", url.QueryEscape(locale),
	).Replace(template)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to, http.StatusSeeOther)
}
