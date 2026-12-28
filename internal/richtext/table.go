package richtext

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

// validateTable checks a table (ADR 0031): rows of equal width, cells holding paragraphs only, so
// tables cannot nest. Merged cells are refused until the editor offers merging.
func validateTable(node map[string]any, path string) error {
	if err := checkKeys(node, path, "type", "attrs", "content"); err != nil {
		return err
	}
	if raw, has := node["attrs"]; has {
		attrs, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s.attrs: expected an object", path)
		}
		if err := checkKeys(attrs, path+".attrs", "caption"); err != nil {
			return err
		}
		if raw, has := attrs["caption"]; has {
			caption, ok := raw.(string)
			if !ok || utf8.RuneCountInString(caption) > maxCaptionChars {
				return fmt.Errorf("%s.attrs.caption: expected a string of at most %d characters", path, maxCaptionChars)
			}
		}
	}
	rows := sliceOf(node["content"])
	if len(rows) == 0 || len(rows) > maxTableRows {
		return fmt.Errorf("%s.content: expected 1 to %d rows", path, maxTableRows)
	}
	width := 0
	for i, raw := range rows {
		rp := fmt.Sprintf("%s.content[%d]", path, i)
		row, ok := raw.(map[string]any)
		if !ok || row["type"] != "tableRow" {
			return fmt.Errorf("%s.type: expected \"tableRow\"", rp)
		}
		if err := checkKeys(row, rp, "type", "content"); err != nil {
			return err
		}
		cells := sliceOf(row["content"])
		if i == 0 {
			width = len(cells)
		}
		if len(cells) == 0 || len(cells) > maxTableColumns || len(cells) != width {
			return fmt.Errorf("%s: every row needs the same number of cells, 1 to %d", rp, maxTableColumns)
		}
		for j, raw := range cells {
			if err := validateCell(raw, fmt.Sprintf("%s.content[%d]", rp, j)); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCell(v any, path string) error {
	cell, ok := v.(map[string]any)
	if !ok || cell["type"] != "tableCell" && cell["type"] != "tableHeader" {
		return fmt.Errorf("%s.type: expected \"tableCell\" or \"tableHeader\"", path)
	}
	if err := checkKeys(cell, path, "type", "attrs", "content"); err != nil {
		return err
	}
	if raw, has := cell["attrs"]; has {
		attrs, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s.attrs: expected an object", path)
		}
		if err := checkKeys(attrs, path+".attrs", "colspan", "rowspan"); err != nil {
			return err
		}
		for name, raw := range attrs {
			if n, ok := intAttr(raw); !ok || n != 1 {
				return fmt.Errorf("%s.attrs.%s: merged cells are not supported", path, name)
			}
		}
	}
	paragraphs := sliceOf(cell["content"])
	if len(paragraphs) == 0 {
		return fmt.Errorf("%s.content: expected at least one paragraph", path)
	}
	for i, raw := range paragraphs {
		pp := fmt.Sprintf("%s.content[%d]", path, i)
		if node, ok := raw.(map[string]any); !ok || node["type"] != "paragraph" {
			return fmt.Errorf("%s.type: unsupported block in a cell", pp)
		}
		if err := validateBlock(raw, pp); err != nil {
			return err
		}
	}
	return nil
}

// renderTable writes a validated table. A header in a first row of headers heads its column; any
// other header heads its row.
func renderTable(b *strings.Builder, node map[string]any, cfg htmlRenderConfig) {
	b.WriteString("<table>")
	attrs, _ := node["attrs"].(map[string]any)
	if caption, _ := attrs["caption"].(string); caption != "" {
		b.WriteString("<caption>" + html.EscapeString(caption) + "</caption>")
	}
	b.WriteString("<tbody>")
	for i, raw := range sliceOf(node["content"]) {
		row, _ := raw.(map[string]any)
		cells := sliceOf(row["content"])
		headerRow := i == 0
		for _, c := range cells {
			cell, _ := c.(map[string]any)
			headerRow = headerRow && cell["type"] == "tableHeader"
		}
		b.WriteString("<tr>")
		for _, c := range cells {
			cell, _ := c.(map[string]any)
			open, end := "<td>", "</td>"
			if cell["type"] == "tableHeader" {
				scope := "row"
				if headerRow {
					scope = "col"
				}
				open, end = `<th scope="`+scope+`">`, "</th>"
			}
			b.WriteString(open)
			renderBlocks(b, sliceOf(cell["content"]), cfg)
			b.WriteString(end)
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
}
