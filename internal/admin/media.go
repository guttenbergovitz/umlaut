package admin

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/media"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// Media is what the upload page needs from the media service (ADR 0049). The page checks the
// viewer's create right on the media type before it calls Upload.
type Media interface {
	Upload(ctx context.Context, owner, title, filename string, data []byte) (content.Record, error)
	MaxBytes() int64
	// Purge removes the cached derivatives of a record that has been deleted.
	Purge(mediaID string) error
	// ServeAdmin serves an original or a preset of a record to an editor who may read it (ADR 0029).
	ServeAdmin(w http.ResponseWriter, r *http.Request, id, file string)
	// ThumbnailPath is where the lists show a record's thumbnail, or empty for a file that is not an image.
	ThumbnailPath(ctx context.Context, id string) (string, error)
}

// Option configures the panel.
type Option func(*handler)

// WithMedia turns on the media upload page and its request. Without it both answer 404.
func WithMedia(m Media) Option {
	return func(h *handler) { h.media = m }
}

// uploadMemory is how much of a multipart form is kept in memory; larger parts spill to disk.
const uploadMemory = 32 << 20

// uploadForm shows the upload page to a viewer who may create media.
func (h *handler) uploadForm(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if _, err := h.loadTarget(r.Context(), s, schema.MediaType, identity.ActionCreate); err != nil {
		h.fail(w, r, schema.MediaType, err)
		return
	}
	h.showUpload(w, r, s, "", http.StatusOK, nil)
}

// uploadMedia stores the uploaded file as a published media record and opens it.
func (h *handler) uploadMedia(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	// The body is cut off just above the limit, so an oversized upload never reaches the store.
	r.Body = http.MaxBytesReader(w, r.Body, h.media.MaxBytes()+(1<<20))
	if err := r.ParseMultipartForm(uploadMemory); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			h.showUpload(w, r, s, "", http.StatusRequestEntityTooLarge, []string{uploadTooLarge})
			return
		}
		h.fail(w, r, schema.MediaType, errMalformed)
		return
	}
	if err := h.accounts.VerifyCSRF(r.Context(), s.token, r.PostFormValue("csrf_token")); err != nil {
		h.fail(w, r, schema.MediaType, errCSRF)
		return
	}
	if _, err := h.loadTarget(r.Context(), s, schema.MediaType, identity.ActionCreate); err != nil {
		h.fail(w, r, schema.MediaType, err)
		return
	}
	title := r.PostFormValue("title")
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		h.showUpload(w, r, s, title, http.StatusUnprocessableEntity, []string{"Choose a file to upload."})
		return
	}
	data, err := readUpload(files[0], h.media.MaxBytes())
	if err != nil {
		h.fail(w, r, schema.MediaType, err)
		return
	}
	rec, err := h.media.Upload(r.Context(), s.user.ID, title, files[0].Filename, data)
	if err != nil {
		h.uploadRefused(w, r, s, title, err)
		return
	}
	http.Redirect(w, r, "/admin/media/"+rec.ID, http.StatusSeeOther)
}

const uploadTooLarge = "The file is larger than the upload limit."

// readUpload reads one uploaded file, at most max bytes plus one, so the media service sees an
// oversized file as oversized.
func readUpload(fh *multipart.FileHeader, max int64) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, max+1))
}

// uploadRefused answers an upload the media service turned down, with the reason on the form.
func (h *handler) uploadRefused(w http.ResponseWriter, r *http.Request, s session, title string, err error) {
	var verr *content.ValidationError
	switch {
	case errors.Is(err, media.ErrUnsupportedType):
		h.showUpload(w, r, s, title, http.StatusUnprocessableEntity, []string{"This file type is not accepted."})
	case errors.Is(err, media.ErrTooLarge):
		h.showUpload(w, r, s, title, http.StatusRequestEntityTooLarge, []string{uploadTooLarge})
	case errors.As(err, &verr):
		problems := make([]string, 0, len(verr.Errors))
		for _, fe := range verr.Errors {
			problems = append(problems, fe.Error())
		}
		h.showUpload(w, r, s, title, http.StatusUnprocessableEntity, problems)
	default:
		h.fail(w, r, schema.MediaType, err)
	}
}

func (h *handler) showUpload(w http.ResponseWriter, r *http.Request, s session, title string, status int, problems []string) {
	h.page(w, r, status, "Upload media", "media", uploadBody(uploadView{CSRF: s.csrf, Path: "/admin/media/upload", Title: title, Problems: problems}))
}

// mediaFile serves a media original or preset to an editor who may read that record, drafts included
// (ADR 0029). Refusals are plain status codes, since the caller is an image request.
func (h *handler) mediaFile(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	t, err := h.loadTarget(r.Context(), s, schema.MediaType, identity.ActionRead)
	if err != nil {
		if errors.Is(err, errNotAllowed) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		http.NotFound(w, r)
		return
	}
	if _, err := h.recordOf(r.Context(), t, r.PathValue("id")); err != nil {
		http.NotFound(w, r)
		return
	}
	h.media.ServeAdmin(w, r, r.PathValue("id"), r.PathValue("file"))
}
