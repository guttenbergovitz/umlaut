package admin_test

import (
	"net/http"
	"strings"
	"testing"
)

// A saved media record shows its preview with the focal point and crop controls the admin script drives
// (ADR 0029).
func TestEditor_MediaRecordShowsItsPreview(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	got := e.do(t, "GET", "/admin/media/"+id, nil, cookie)
	body := got.Body.String()
	for _, want := range []string{
		`class="media-preview"`,
		`data-focal-picker`,
		`data-focal-marker`,
		`data-crop-rect`,
		`data-crop-reset`,
		`data-media-mode="focal"`,
		`data-media-mode="crop"`,
		`src="/admin/media/` + id + `/original"`,
		`data-editor-form`,
		`<dt>Type</dt>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("editor is missing %s", want)
		}
	}
}

// The file's own fields are read from the upload, so the editor shows them and does not take edits.
func TestEditor_MediaFileFieldsAreReadOnly(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	id := uploadedID(t, e, cookie)
	body := e.do(t, "GET", "/admin/media/"+id, nil, cookie).Body.String()
	i := strings.Index(body, `name="mime"`)
	if i < 0 {
		t.Fatal("no mime field on the editor")
	}
	start := strings.LastIndex(body[:i], "<input")
	tag, _, _ := strings.Cut(body[start:], ">")
	if !strings.Contains(tag, "readonly") {
		t.Errorf("mime is editable: %s", tag)
	}
}

// Choosing a file on the upload page sends it at once, as the admin script expects.
func TestUploadPage_FileInputSubmitsOnChoice(t *testing.T) {
	e := newMediaEnv(t)
	cookie := signIn(t, e, "root")
	got := e.do(t, "GET", "/admin/media/upload", nil, cookie)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `data-media-file`) {
		t.Errorf("upload file input has no data-media-file")
	}
}
