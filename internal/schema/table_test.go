package schema

import (
	"strings"
	"testing"
)

const tableModel = `
collections:
  products:
    fields:
      specs:
        type: table
        header: both
        max_rows: 2
        max_columns: 2
      page:
        type: group
        fields:
          prices:
            type: table
            cells: [text, link]
            caption: true
`

func cell(kind, text string, marks ...any) map[string]any {
	node := map[string]any{"type": "text", "text": text}
	if marks != nil {
		node["marks"] = marks
	}
	return map[string]any{"type": kind, "content": []any{map[string]any{"type": "paragraph", "content": []any{node}}}}
}

func tableDoc(rows ...[]any) map[string]any {
	out := []any{}
	for _, r := range rows {
		out = append(out, map[string]any{"type": "tableRow", "content": r})
	}
	return map[string]any{"type": "doc", "content": []any{map[string]any{"type": "table", "content": out}}}
}

func TestTableField_HoldsOneTableOfItsShape(t *testing.T) {
	model, err := Load([]byte(tableModel))
	if err != nil {
		t.Fatal(err)
	}
	specs := model.Collections["products"].Fields["specs"]
	th, td := cell("tableHeader", "h"), cell("tableCell", "d")
	good := tableDoc([]any{th, th}, []any{th, td})
	if msg := checkValue(specs, good); msg != "" {
		t.Fatalf("good table: %s", msg)
	}
	captioned := tableDoc([]any{th})
	captioned["content"].([]any)[0].(map[string]any)["attrs"] = map[string]any{"caption": "c"}
	link := map[string]any{"type": "link", "attrs": map[string]any{"href": "/a"}}
	for name, v := range map[string]any{
		"not a document":  "text",
		"no table":        map[string]any{"type": "doc", "content": []any{map[string]any{"type": "paragraph"}}},
		"two tables":      map[string]any{"type": "doc", "content": []any{good["content"].([]any)[0], good["content"].([]any)[0]}},
		"too many rows":   tableDoc([]any{th}, []any{th}, []any{th}),
		"too wide":        tableDoc([]any{th, th, th}),
		"missing header":  tableDoc([]any{th, td}, []any{th, td}),
		"header too many": tableDoc([]any{th, th}, []any{th, th}),
		"caption":         captioned,
		"link":            tableDoc([]any{cell("tableHeader", "x", link)}),
	} {
		if checkValue(specs, v) == "" {
			t.Errorf("%s: accepted", name)
		}
	}
	prices := model.Collections["products"].Fields["page"].Fields["prices"]
	plain := tableDoc([]any{cell("tableCell", "x", link)})
	plain["content"].([]any)[0].(map[string]any)["attrs"] = map[string]any{"caption": "c"}
	if msg := checkValue(prices, plain); msg != "" {
		t.Errorf("a link and a caption where allowed: %s", msg)
	}
}

func TestTableField_RefusesBadOptions(t *testing.T) {
	for _, options := range []string{
		"cells: [video]", "cells: [image]", "cells: [link]", "header: top", "max_rows: 101", "max_columns: -1", "repeatable: true",
	} {
		_, err := Load([]byte("collections:\n  a:\n    fields:\n      t:\n        type: table\n        " + options + "\n"))
		if err == nil {
			t.Errorf("%s: accepted", options)
		}
	}
	_, err := Load([]byte("collections:\n  a:\n    fields:\n      t:\n        type: text\n        header: row\n"))
	if err == nil || !strings.Contains(err.Error(), "table") {
		t.Errorf("table options on a text field: %v", err)
	}
}
