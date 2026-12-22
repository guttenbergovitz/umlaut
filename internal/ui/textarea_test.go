package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestTextAreaField_RendersATextareaWithTheKitHeight(t *testing.T) {
	var buf bytes.Buffer
	if err := TextAreaField(TextAreaFieldProps{ID: "summary", Caption: "Summary", Value: "Kept text"}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{`<textarea`, `name="summary"`, `class="ui-input"`, `rows="6"`, `>Kept text</textarea>`} {
		if !strings.Contains(got, want) {
			t.Errorf("textarea markup missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, `<input`) {
		t.Error("a textarea field rendered an input")
	}
}
