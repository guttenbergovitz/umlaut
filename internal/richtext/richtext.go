// Package richtext validates and renders the ProseMirror JSON document subset defined in ADR 0030.
// It accepts only the allowlisted block nodes, inline nodes, marks, and attributes, rejecting
// unknown keys with the offending path. HTML rendering validates first and escapes every text
// value and attribute.
package richtext

import (
	"fmt"
	"html"
	"math"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxHrefBytes    = 2048
	maxAltChars     = 1000
	maxCaptionChars = 500
	maxTableRows    = 100
	maxTableColumns = 20
)

// Validate checks that v is a valid ProseMirror document tree conforming to ADR 0030.
// Errors name the failing path inside the document.
func Validate(v any) error {
	doc, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("expected a document object")
	}
	if err := checkKeys(doc, "", "type", "content"); err != nil {
		return err
	}
	t, _ := doc["type"].(string)
	if t != "doc" {
		return fmt.Errorf("type: expected \"doc\", got %q", t)
	}
	raw, hasContent := doc["content"]
	if !hasContent {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("content: expected an array of blocks")
	}
	for i, item := range items {
		if err := validateBlock(item, fmt.Sprintf("content[%d]", i)); err != nil {
			return err
		}
	}
	return nil
}

type htmlRenderConfig struct {
	mediaURL func(mediaID string) string
}

// HTMLOption customises RenderHTML output (default: library image URLs at /media/<id>/large.webp).
type HTMLOption func(*htmlRenderConfig)

// WithMediaURL sets how an image block's media ID is turned into an <img src>. Nil functions are ignored.
func WithMediaURL(fn func(mediaID string) string) HTMLOption {
	return func(c *htmlRenderConfig) {
		if fn != nil {
			c.mediaURL = fn
		}
	}
}

// RenderHTML validates v against ADR 0030 and returns safe HTML generated from the tree.
func RenderHTML(v any, opts ...HTMLOption) (string, error) {
	if err := Validate(v); err != nil {
		return "", err
	}
	cfg := htmlRenderConfig{mediaURL: func(id string) string { return "/media/" + id + "/large.webp" }}
	for _, opt := range opts {
		opt(&cfg)
	}
	doc := v.(map[string]any)
	var b strings.Builder
	renderBlocks(&b, sliceOf(doc["content"]), cfg)
	return b.String(), nil
}

// MediaIDs returns the sorted, deduplicated media record IDs referenced by image blocks in v.
func MediaIDs(v any) []string {
	doc, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var ids []string
	collectMediaIDs(&ids, sliceOf(doc["content"]))
	slices.Sort(ids)
	return slices.Compact(ids)
}

func collectMediaIDs(out *[]string, blocks []any) {
	for _, raw := range blocks {
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		switch node["type"] {
		case "image":
			if attrs, ok := node["attrs"].(map[string]any); ok {
				if id, ok := attrs["media"].(string); ok && id != "" {
					*out = append(*out, id)
				}
			}
		case "blockquote":
			collectMediaIDs(out, sliceOf(node["content"]))
		case "bulletList", "orderedList":
			for _, li := range sliceOf(node["content"]) {
				if m, ok := li.(map[string]any); ok {
					collectMediaIDs(out, sliceOf(m["content"]))
				}
			}
		}
	}
}

// ValidHref reports whether href is an allowed link destination under ADR 0030:
// an http or https URL with a non-empty host, a root-relative path (not protocol-relative "//"),
// or a fragment reference ("#...").
func ValidHref(href string) bool {
	if href == "" || len(href) > maxHrefBytes {
		return false
	}
	for _, r := range href {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' {
			return false
		}
	}
	for i := 0; i < len(href); i++ {
		if href[i] == '%' {
			if i+2 >= len(href) || !isHex(href[i+1]) || !isHex(href[i+2]) {
				return false
			}
			i += 2
		}
	}
	if strings.HasPrefix(href, "#") || (strings.HasPrefix(href, "/") && !strings.HasPrefix(href, "//")) {
		return true
	}
	if !strings.HasPrefix(strings.ToLower(href), "http://") && !strings.HasPrefix(strings.ToLower(href), "https://") {
		return false
	}
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Hostname() != ""
}

func isHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func validateBlock(v any, path string) error {
	node, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: expected a node object", path)
	}
	t, _ := node["type"].(string)
	switch t {
	case "paragraph":
		if err := checkKeys(node, path, "type", "content"); err != nil {
			return err
		}
		return validateInlines(node["content"], path+".content")
	case "heading":
		if err := checkKeys(node, path, "type", "attrs", "content"); err != nil {
			return err
		}
		level, err := headingLevel(node["attrs"], path+".attrs")
		if err != nil {
			return err
		}
		if level < 2 || level > 4 {
			return fmt.Errorf("%s.attrs.level: expected 2, 3 or 4, got %d", path, level)
		}
		return validateInlines(node["content"], path+".content")
	case "bulletList":
		if err := checkKeys(node, path, "type", "content"); err != nil {
			return err
		}
		return validateListItems(node["content"], path+".content")
	case "orderedList":
		if err := checkKeys(node, path, "type", "attrs", "content"); err != nil {
			return err
		}
		if raw, ok := node["attrs"]; ok {
			attrs, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.attrs: expected an object", path)
			}
			if err := checkKeys(attrs, path+".attrs", "start"); err != nil {
				return err
			}
			if rawStart, has := attrs["start"]; has {
				n, ok := intAttr(rawStart)
				if !ok || n < 1 {
					return fmt.Errorf("%s.attrs.start: expected a positive integer", path)
				}
			}
		}
		return validateListItems(node["content"], path+".content")
	case "blockquote":
		if err := checkKeys(node, path, "type", "content"); err != nil {
			return err
		}
		return validateBlockSlice(node["content"], path+".content")
	case "image":
		return validateImage(node, path)
	case "table":
		return validateTable(node, path)
	case "embed":
		return validateEmbed(node, path)
	default:
		return fmt.Errorf("%s.type: unsupported block %q", path, t)
	}
}

// validateImage checks an image block referencing a media record ID (ADR 0031).
func validateImage(node map[string]any, path string) error {
	if err := checkKeys(node, path, "type", "attrs"); err != nil {
		return err
	}
	attrs, ok := node["attrs"].(map[string]any)
	if !ok {
		return fmt.Errorf("%s.attrs: expected an object", path)
	}
	if err := checkKeys(attrs, path+".attrs", "media", "alt", "caption"); err != nil {
		return err
	}
	mediaID, ok := attrs["media"].(string)
	if !ok || !validMediaID(mediaID) {
		return fmt.Errorf("%s.attrs.media: expected a media record ID", path)
	}
	if rawAlt, has := attrs["alt"]; has {
		alt, ok := rawAlt.(string)
		if !ok {
			return fmt.Errorf("%s.attrs.alt: expected a string", path)
		}
		if utf8.RuneCountInString(alt) > maxAltChars {
			return fmt.Errorf("%s.attrs.alt: longer than %d characters", path, maxAltChars)
		}
	}
	if rawCap, has := attrs["caption"]; has {
		caption, ok := rawCap.(string)
		if !ok {
			return fmt.Errorf("%s.attrs.caption: expected a string", path)
		}
		if utf8.RuneCountInString(caption) > maxCaptionChars {
			return fmt.Errorf("%s.attrs.caption: longer than %d characters", path, maxCaptionChars)
		}
	}
	return nil
}

// validMediaID accepts a non-empty record identifier without URL or path characters.
func validMediaID(id string) bool {
	if id == "" || strings.Contains(id, "://") {
		return false
	}
	for _, r := range id {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '/' || r == '\\' || r == '?' || r == '#' {
			return false
		}
	}
	return true
}

func validateListItems(raw any, path string) error {
	if raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%s: expected an array", path)
	}
	for i, item := range items {
		ip := fmt.Sprintf("%s[%d]", path, i)
		node, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected a node object", ip)
		}
		if err := checkKeys(node, ip, "type", "content"); err != nil {
			return err
		}
		if t, _ := node["type"].(string); t != "listItem" {
			return fmt.Errorf("%s.type: expected \"listItem\", got %q", ip, t)
		}
		if err := validateBlockSlice(node["content"], ip+".content"); err != nil {
			return err
		}
	}
	return nil
}

func validateBlockSlice(raw any, path string) error {
	if raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%s: expected an array", path)
	}
	for i, item := range items {
		if err := validateBlock(item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}
	return nil
}

func validateInlines(raw any, path string) error {
	if raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%s: expected an array", path)
	}
	for i, item := range items {
		ip := fmt.Sprintf("%s[%d]", path, i)
		node, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected a node object", ip)
		}
		t, _ := node["type"].(string)
		switch t {
		case "hardBreak":
			if err := checkKeys(node, ip, "type"); err != nil {
				return err
			}
		case "text":
			if err := checkKeys(node, ip, "type", "text", "marks"); err != nil {
				return err
			}
			if _, ok := node["text"].(string); !ok {
				return fmt.Errorf("%s.text: expected a string", ip)
			}
			if rawMarks, has := node["marks"]; has {
				if err := validateMarks(rawMarks, ip+".marks"); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("%s.type: unsupported inline %q", ip, t)
		}
	}
	return nil
}

func validateMarks(raw any, path string) error {
	marks, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%s: expected an array", path)
	}
	for i, m := range marks {
		mp := fmt.Sprintf("%s[%d]", path, i)
		mark, ok := m.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected a mark object", mp)
		}
		t, _ := mark["type"].(string)
		switch t {
		case "bold", "italic":
			if err := checkKeys(mark, mp, "type"); err != nil {
				return err
			}
		case "link":
			if err := checkKeys(mark, mp, "type", "attrs"); err != nil {
				return err
			}
			attrs, ok := mark["attrs"].(map[string]any)
			if !ok {
				return fmt.Errorf("%s.attrs: expected an object", mp)
			}
			if err := checkKeys(attrs, mp+".attrs", "href"); err != nil {
				return err
			}
			href, ok := attrs["href"].(string)
			if !ok || !ValidHref(href) {
				return fmt.Errorf("%s.attrs.href: invalid link destination", mp)
			}
		default:
			return fmt.Errorf("%s.type: unsupported mark %q", mp, t)
		}
	}
	return nil
}

func headingLevel(raw any, path string) (int, error) {
	attrs, ok := raw.(map[string]any)
	if !ok {
		return 0, fmt.Errorf("%s: expected an object", path)
	}
	if err := checkKeys(attrs, path, "level"); err != nil {
		return 0, err
	}
	n, ok := intAttr(attrs["level"])
	if !ok {
		return 0, fmt.Errorf("%s.level: expected an integer", path)
	}
	return n, nil
}

func intAttr(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}

func checkKeys(m map[string]any, path string, allowed ...string) error {
	for k := range m {
		found := false
		for _, a := range allowed {
			if k == a {
				found = true
				break
			}
		}
		if !found {
			if path == "" {
				return fmt.Errorf("%s: unsupported attribute", k)
			}
			return fmt.Errorf("%s.%s: unsupported attribute", path, k)
		}
	}
	return nil
}

func sliceOf(v any) []any {
	s, _ := v.([]any)
	return s
}

func renderBlocks(b *strings.Builder, nodes []any, cfg htmlRenderConfig) {
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		switch node["type"] {
		case "paragraph":
			b.WriteString("<p>")
			renderInlines(b, sliceOf(node["content"]))
			b.WriteString("</p>")
		case "heading":
			attrs, _ := node["attrs"].(map[string]any)
			level, _ := intAttr(attrs["level"])
			fmt.Fprintf(b, "<h%d>", level)
			renderInlines(b, sliceOf(node["content"]))
			fmt.Fprintf(b, "</h%d>", level)
		case "bulletList":
			b.WriteString("<ul>")
			renderListItems(b, sliceOf(node["content"]), cfg)
			b.WriteString("</ul>")
		case "orderedList":
			start := 1
			if attrs, ok := node["attrs"].(map[string]any); ok {
				if n, ok := intAttr(attrs["start"]); ok && n > 1 {
					start = n
				}
			}
			if start > 1 {
				fmt.Fprintf(b, `<ol start="%d">`, start)
			} else {
				b.WriteString("<ol>")
			}
			renderListItems(b, sliceOf(node["content"]), cfg)
			b.WriteString("</ol>")
		case "blockquote":
			b.WriteString("<blockquote>")
			renderBlocks(b, sliceOf(node["content"]), cfg)
			b.WriteString("</blockquote>")
		case "table":
			renderTable(b, node, cfg)
		case "embed":
			renderEmbed(b, node)
		case "image":
			attrs, _ := node["attrs"].(map[string]any)
			mediaID, _ := attrs["media"].(string)
			alt, _ := attrs["alt"].(string)
			caption, _ := attrs["caption"].(string)
			b.WriteString(`<figure><img src="`)
			b.WriteString(html.EscapeString(cfg.mediaURL(mediaID)))
			b.WriteString(`" alt="`)
			b.WriteString(html.EscapeString(alt))
			b.WriteString(`">`)
			if caption != "" {
				b.WriteString("<figcaption>")
				b.WriteString(html.EscapeString(caption))
				b.WriteString("</figcaption>")
			}
			b.WriteString("</figure>")
		}
	}
}

func renderListItems(b *strings.Builder, items []any, cfg htmlRenderConfig) {
	for _, raw := range items {
		node, _ := raw.(map[string]any)
		b.WriteString("<li>")
		renderBlocks(b, sliceOf(node["content"]), cfg)
		b.WriteString("</li>")
	}
}

func renderInlines(b *strings.Builder, nodes []any) {
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		switch node["type"] {
		case "hardBreak":
			b.WriteString("<br>")
		case "text":
			text, _ := node["text"].(string)
			rendered := html.EscapeString(text)
			for _, rm := range sliceOf(node["marks"]) {
				m, _ := rm.(map[string]any)
				switch m["type"] {
				case "bold":
					rendered = "<strong>" + rendered + "</strong>"
				case "italic":
					rendered = "<em>" + rendered + "</em>"
				case "link":
					attrs, _ := m["attrs"].(map[string]any)
					href, _ := attrs["href"].(string)
					rendered = `<a href="` + html.EscapeString(href) + `">` + rendered + "</a>"
				}
			}
			b.WriteString(rendered)
		}
	}
}
