package richtext

import (
	"strings"
	"testing"
)

func cell(kind, text string) map[string]any {
	return map[string]any{"type": kind, "content": []any{
		map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": text}}},
	}}
}

func row(cells ...any) map[string]any { return map[string]any{"type": "tableRow", "content": cells} }

func tableDoc(table map[string]any) map[string]any {
	return map[string]any{"type": "doc", "content": []any{table}}
}

func TestTable_RendersHeadersWithTheirScope(t *testing.T) {
	doc := tableDoc(map[string]any{"type": "table", "attrs": map[string]any{"caption": "Prices <2026>"}, "content": []any{
		row(cell("tableHeader", "Plan"), cell("tableHeader", "Price")),
		row(cell("tableHeader", "Small"), cell("tableCell", "1 & 2")),
	}})
	got, err := RenderHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := `<table><caption>Prices &lt;2026&gt;</caption><tbody>` +
		`<tr><th scope="col"><p>Plan</p></th><th scope="col"><p>Price</p></th></tr>` +
		`<tr><th scope="row"><p>Small</p></th><td><p>1 &amp; 2</p></td></tr></tbody></table>`
	if got != want {
		t.Errorf("html =\n%s\nwant\n%s", got, want)
	}
}

func TestTable_RefusesWhatTheGrammarDoesNotAllow(t *testing.T) {
	two := []any{cell("tableCell", "a"), cell("tableCell", "b")}
	table := func(rows ...any) map[string]any { return map[string]any{"type": "table", "content": rows} }
	spanned := cell("tableCell", "a")
	spanned["attrs"] = map[string]any{"colspan": float64(2)}
	nested := map[string]any{"type": "tableCell", "content": []any{table(row(two...))}}
	wide := make([]any, 21)
	for i := range wide {
		wide[i] = cell("tableCell", "a")
	}
	tall := make([]any, 101)
	for i := range tall {
		tall[i] = row(two...)
	}
	for name, c := range map[string]struct {
		table map[string]any
		path  string
	}{
		"no rows":       {table(), "content[0].content"},
		"empty row":     {table(row()), "content[0].content[0]"},
		"ragged rows":   {table(row(two...), row(two[0])), "content[0].content[1]"},
		"merged cells":  {table(row(spanned)), "colspan"},
		"nested table":  {table(row(nested)), "unsupported block"},
		"empty cell":    {table(row(map[string]any{"type": "tableCell"})), "content"},
		"too wide":      {table(row(wide...)), "content[0].content[0]"},
		"too tall":      {table(tall...), "content[0].content"},
		"other in row":  {table(row(map[string]any{"type": "paragraph"})), "tableCell"},
		"other in rows": {table(map[string]any{"type": "paragraph"}), "tableRow"},
		"long caption":  {map[string]any{"type": "table", "attrs": map[string]any{"caption": strings.Repeat("x", 501)}, "content": []any{row(two...)}}, "caption"},
	} {
		err := Validate(tableDoc(c.table))
		if err == nil || !strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: error = %v, want one naming %q", name, err, c.path)
		}
	}
	// Spans of one are what the editor writes by default.
	plain := cell("tableCell", "a")
	plain["attrs"] = map[string]any{"colspan": float64(1), "rowspan": float64(1)}
	if err := Validate(tableDoc(table(row(plain)))); err != nil {
		t.Errorf("unit spans: %v", err)
	}
}
