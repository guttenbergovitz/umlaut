package schema

import (
	"strings"
	"testing"
)

const noMediaModel = `collections:
  articles:
    fields:
      title: {type: text}
`

func TestMediaBuiltIn_IsAlwaysPresent(t *testing.T) {
	m, err := Load([]byte(noMediaModel))
	if err != nil {
		t.Fatal(err)
	}
	media, ok := m.Collections["media"]
	if !ok {
		t.Fatal("the built-in media collection is missing")
	}
	if !media.Fields["title"].Required || media.Label != "title" {
		t.Errorf("media title is not required or is not the label")
	}
	for name, want := range map[string]FieldType{
		"alt": Text, "focal_x": Number, "focal_y": Number,
		"filename": Text, "mime": Text, "bytes": Number, "width": Number, "height": Number,
	} {
		if got := media.Fields[name].Type; got != want {
			t.Errorf("media.%s type = %q, want %q", name, got, want)
		}
	}
}

func TestMediaBuiltIn_CannotBeDeclaredByTheModel(t *testing.T) {
	_, err := Load([]byte(`collections:
  media:
    fields:
      title: {type: text}
`))
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("declaring media = %v, want a reserved-name error", err)
	}
}
