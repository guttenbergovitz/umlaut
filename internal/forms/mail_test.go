package forms_test

import (
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/forms"
)

func TestLoad_ChecksTheNotificationRecipients(t *testing.T) {
	set, err := forms.Load([]byte("forms:\n  f:\n    retention_days: 1\n    notify: [\"Office <office@example.org>\"]\n    fields: {a: {type: text}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f, _ := set.Get("f"); len(f.Notify) != 1 || f.Notify[0] != "office@example.org" {
		t.Errorf("notify = %v", f.Notify)
	}
	if _, err = forms.Load([]byte("forms:\n  f:\n    retention_days: 1\n    notify: [nobody]\n    fields: {a: {type: text}}\n")); err == nil {
		t.Error("a bad recipient was accepted")
	}
}
