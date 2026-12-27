package admin_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestEditor_ShowsASectionErrorAtItsField(t *testing.T) {
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(`
collections:
  pages:
    fields:
      title: {type: text, required: true}
      sections:
        type: blocks
        label: Page sections
        repeatable: true
        blocks:
          quote:
            label: Quote
            fields:
              words: {type: textarea, label: Words, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	e := env{h: admin.New(ids, svc, nil), ids: ids, svc: svc, root: root}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/pages/new", nil, cookie).Body.String())
	page := e.do(t, "POST", "/admin/pages/new", url.Values{
		"csrf_token": {csrf}, "title": {"T"},
		"sections.0.__present": {"1"}, "sections.0.type": {"quote"}, "sections.0.words": {"fine"},
		"sections.1.__present": {"1"}, "sections.1.type": {"quote"},
	}, cookie).Body.String()
	for _, want := range []string{
		`href="#field-sections.1.words"`, "Page sections, 2. Quote, Words (required): is required",
		`id="field-sections.1.words"`, `<li>is required</li>`,
		`<summary autofocus>2. Quote (1 error)</summary>`, "title (required)",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "item 2 field") {
		t.Error("the raw message is shown")
	}
}
