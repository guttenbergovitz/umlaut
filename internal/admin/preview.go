package admin

import (
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/preview"
)

// previewLinkTTL is how long the preview link on an editor page stays valid. The page is re-rendered
// on each visit, so a short life is enough.
const previewLinkTTL = time.Hour

// WithPreview turns on the "Preview draft" link of a draft record (ADR 0053). The secret must be the
// one the API signs previews with (UMLAUT_PREVIEW_SECRET). Without it no link is shown.
func WithPreview(secret []byte) Option {
	return func(h *handler) { h.previewSecret = secret }
}

// previewHref returns the API path that serves the draft with a fresh preview token, or "" when
// previews are off or the record is live or deleted.
func (h *handler) previewHref(typ, id string, rec content.Record) string {
	if len(h.previewSecret) == 0 || rec.Published || rec.DeletedAt != nil {
		return ""
	}
	tok, err := preview.Sign(h.previewSecret, typ, id, time.Now().Add(previewLinkTTL))
	if err != nil {
		return ""
	}
	return "/api/v1/" + typ + "/" + id + "/preview?token=" + tok
}
