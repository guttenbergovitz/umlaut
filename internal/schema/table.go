package schema

import (
	"fmt"
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/richtext"
)

// The limits of a table in rich text (ADR 0031) bound a table field too.
const (
	maxRows    = 100
	maxColumns = 20
)

// IsDocument reports whether the field holds a rich text document: rich text, or one table.
func (f Field) IsDocument() bool {
	return f.Type == RichText || f.Type == Table
}

func (f Field) hasTableOptions() bool {
	return f.Cells != nil || f.Header != "" || f.MaxRows != 0 || f.MaxColumns != 0 || f.Caption
}

func checkTableOptions(cname, fname string, f Field) error {
	at := fmt.Sprintf("collection %s field %s", cname, fname)
	for _, kind := range f.Cells {
		if kind != "text" && kind != "link" {
			return fmt.Errorf("%s: cells can be text and link; %q is not supported", at, kind)
		}
	}
	switch {
	case f.Repeatable:
		return fmt.Errorf("%s: a table field holds one table", at)
	case f.Cells != nil && !slices.Contains(f.Cells, "text"):
		return fmt.Errorf("%s: cells must include text", at)
	case !slices.Contains([]string{"", "none", "row", "column", "both"}, f.Header):
		return fmt.Errorf("%s: header can be none, row, column or both", at)
	case f.MaxRows < 0 || f.MaxRows > maxRows || f.MaxColumns < 0 || f.MaxColumns > maxColumns:
		return fmt.Errorf("%s: max_rows is at most %d and max_columns at most %d", at, maxRows, maxColumns)
	}
	return nil
}

// checkTable checks the value of a table field: a document holding one table of the declared shape.
func checkTable(f Field, v any) string {
	if err := richtext.Validate(v); err != nil {
		return err.Error()
	}
	doc, _ := v.(map[string]any)
	content, _ := doc["content"].([]any)
	if len(content) != 1 {
		return "expected one table"
	}
	table, _ := content[0].(map[string]any)
	if table["type"] != "table" {
		return "expected one table"
	}
	attrs, _ := table["attrs"].(map[string]any)
	if caption, _ := attrs["caption"].(string); caption != "" && !f.Caption {
		return "this table has no caption"
	}
	rows, _ := table["content"].([]any)
	if f.MaxRows > 0 && len(rows) > f.MaxRows {
		return fmt.Sprintf("has more than %d rows", f.MaxRows)
	}
	for r, raw := range rows {
		row, _ := raw.(map[string]any)
		cells, _ := row["content"].([]any)
		if f.MaxColumns > 0 && len(cells) > f.MaxColumns {
			return fmt.Sprintf("has more than %d columns", f.MaxColumns)
		}
		for c, raw := range cells {
			cell, _ := raw.(map[string]any)
			header := r == 0 && (f.Header == "row" || f.Header == "both") || c == 0 && (f.Header == "column" || f.Header == "both")
			if header != (cell["type"] == "tableHeader") {
				return "header cells do not match the field: " + headerRule(f.Header)
			}
			if !slices.Contains(f.Cells, "link") && hasLink(cell) {
				return "links are not allowed in this table"
			}
		}
	}
	return ""
}

func headerRule(header string) string {
	switch header {
	case "row":
		return "the first row is the header"
	case "column":
		return "the first column is the header"
	case "both":
		return "the first row and the first column are headers"
	default:
		return "there are none"
	}
}

// hasLink looks for a link mark anywhere below a node.
func hasLink(node map[string]any) bool {
	marks, _ := node["marks"].([]any)
	for _, raw := range marks {
		if mark, _ := raw.(map[string]any); mark["type"] == "link" {
			return true
		}
	}
	content, _ := node["content"].([]any)
	return slices.ContainsFunc(content, func(raw any) bool {
		child, _ := raw.(map[string]any)
		return hasLink(child)
	})
}
