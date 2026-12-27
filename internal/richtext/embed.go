package richtext

import (
	"fmt"
	"html"
	"strings"

	"github.com/guttenbergovitz/umlaut/internal/embed"
)

// embedVideo reads the video an embed node names.
func embedVideo(attrs map[string]any) embed.Video {
	provider, _ := attrs["provider"].(string)
	id, _ := attrs["id"].(string)
	hash, _ := attrs["hash"].(string)
	return embed.Video{Provider: provider, ID: id, Hash: hash}
}

// validateEmbed checks a video or map block (ADR 0031): an allowlisted provider and ID, never HTML or an
// address, and a picture only from the provider's image host.
func validateEmbed(node map[string]any, path string) error {
	if err := checkKeys(node, path, "type", "attrs"); err != nil {
		return err
	}
	attrs, ok := node["attrs"].(map[string]any)
	if !ok {
		return fmt.Errorf("%s.attrs: expected an object", path)
	}
	if _, err := embed.FromValue(attrs); err != nil {
		return fmt.Errorf("%s.attrs: %w", path, err)
	}
	return nil
}

// renderEmbed writes a validated video as a link with its picture. No player is loaded: a site swaps
// one in on click, from the data attributes and the provider's own template.
func renderEmbed(b *strings.Builder, node map[string]any) {
	attrs, _ := node["attrs"].(map[string]any)
	v := embedVideo(attrs)
	title, _ := attrs["title"].(string)
	if title == "" {
		title = v.URL()
	}
	fmt.Fprintf(b, `<figure class="rich-embed" data-embed="%s" data-id="%s"><a href="%s">`, v.Provider, html.EscapeString(v.ID), html.EscapeString(v.URL()))
	if thumbnail, _ := attrs["thumbnail"].(string); thumbnail != "" {
		b.WriteString(`<img src="` + html.EscapeString(thumbnail) + `" alt="">`)
	}
	b.WriteString(html.EscapeString(title) + "</a></figure>")
}
