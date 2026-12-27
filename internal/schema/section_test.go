package schema

import (
	"strings"
	"testing"
)

func TestSection_IsForTopLevelFieldsOfTheMainColumn(t *testing.T) {
	for name, model := range map[string]string{
		"sidebar":   "collections:\n  a:\n    fields:\n      x: {type: text, section: S, placement: sidebar}\n",
		"sub-field": "collections:\n  a:\n    fields:\n      g:\n        type: group\n        fields:\n          x: {type: text, section: S}\n",
	} {
		if _, err := Load([]byte(model)); err == nil || !strings.Contains(err.Error(), "section") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
