package schema

import (
	"reflect"
	"testing"
)

func TestDefaults_FillOnlyWhatIsMissing(t *testing.T) {
	model, err := Load([]byte(`collections:
  a:
    fields:
      count:
        type: integer
        default: 3
        min: 1
        max: 5
      live:
        type: boolean
        default: true
      tags:
        type: select
        options: [x, y]
        multiple: true
        default: [y]
      title:
        type: text
`))
	if err != nil {
		t.Fatal(err)
	}
	coll := model.Collections["a"]
	data := map[string]any{"live": false}
	coll.ApplyDefaults(data)
	want := map[string]any{"count": float64(3), "live": false, "tags": []any{"y"}}
	if !reflect.DeepEqual(data, want) {
		t.Errorf("data = %#v, want %#v", data, want)
	}
	for v, ok := range map[float64]bool{0: false, 1: true, 5: true, 6: false} {
		if msg := checkValue(coll.Fields["count"], v); (msg == "") != ok {
			t.Errorf("count %v: %q", v, msg)
		}
	}
}

func TestDefaults_RefusedWhenTheyDoNotFit(t *testing.T) {
	for _, field := range []string{
		"{type: integer, default: 1.5}", "{type: integer, default: 9, max: 5}", "{type: select, options: [x], default: z}",
		"{type: date, default: 2026-01-01}", "{type: slug, default: x}", "{type: text, repeatable: true, default: x}",
		"{type: text, min: 1}", "{type: number, min: 2, max: 1}",
		"{type: group, fields: {n: {type: text, default: x}}}",
	} {
		if _, err := Load([]byte("collections:\n  a:\n    fields:\n      f: " + field + "\n")); err == nil {
			t.Errorf("%s: accepted", field)
		}
	}
}
