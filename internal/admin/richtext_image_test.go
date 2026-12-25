package admin_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/media"
)

func TestInlineMedia_ImagesOnlyForImageFieldsAndRichText(t *testing.T) {
	e := newEnvModel(t, `collections:
  articles:
    label: title
    fields:
      title: {type: text}
      body: {type: richtext}
      hero: {type: image}
`)
	m := media.New(e.svc, media.DiskStore{Dir: t.TempDir()}, 1<<20)
	e.h = admin.New(e.ids, e.svc, nil, admin.WithMedia(m))
	cookie := signIn(t, e, "root")

	form := e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String()
	for _, want := range []string{`data-rt-action="image"`, `data-reference-type="media:image"`} {
		if !strings.Contains(form, want) {
			t.Errorf("editor has no %s", want)
		}
	}
	csrf := csrfFrom(t, form)

	send := func(kind, name string, file []byte) (int, string) {
		t.Helper()
		rec := uploadJSON(t, e, cookie, map[string]string{"csrf_token": csrf, "kind": kind}, name, file)
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("answer is not JSON: %d %s", rec.Code, rec.Body.String())
		}
		return rec.Code, body["id"]
	}
	pdf := []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	code, pdfID := send("", "doc.pdf", pdf)
	if code != http.StatusCreated {
		t.Fatalf("pdf upload = %d", code)
	}
	_, pngID := send("image", "cat.png", pngFile(t))
	if code, _ = send("image", "again.pdf", pdf); code != http.StatusUnprocessableEntity {
		t.Fatalf("pdf upload as image = %d, want 422", code)
	}
	if got := mediaCount(t, e); got != 2 {
		t.Fatalf("media records = %d, want 2: a refused file must not be stored", got)
	}

	list := e.do(t, "GET", "/admin/media:image/options?q=", nil, cookie).Body.String()
	if !strings.Contains(list, pngID) || strings.Contains(list, pdfID) {
		t.Fatalf("image options = %s", list)
	}
	if all := e.do(t, "GET", "/admin/media/options", nil, cookie).Body.String(); !strings.Contains(all, pdfID) {
		t.Fatalf("file options must keep every file: %s", all)
	}
}
