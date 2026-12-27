package schema

import "testing"

func TestFileRules_AcceptAndLimit(t *testing.T) {
	model, err := Load(selectModel("{type: file, accept: [pdf, png], multiple: true, max_items: 2}"))
	if err != nil {
		t.Fatal(err)
	}
	f := model.Collections["a"].Fields["f"]
	if !f.Accepts("application/pdf") || !f.Accepts("image/png") || f.Accepts("image/jpeg") {
		t.Error("accept does not match the listed formats only")
	}
	for _, field := range []string{
		"{type: file, accept: [docx]}", "{type: image, accept: [pdf]}", "{type: text, accept: [pdf]}",
		"{type: file, max_items: 2}", "{type: group, fields: {n: {type: text, accept: [pdf]}}}",
	} {
		if _, err := Load(selectModel(field)); err == nil {
			t.Errorf("%s: accepted", field)
		}
	}
	if _, err := Load(selectModel("{type: group, fields: {n: {type: image, multiple: true, max_items: 2, accept: [png]}}}")); err != nil {
		t.Errorf("rules inside a group: %v", err)
	}
}
