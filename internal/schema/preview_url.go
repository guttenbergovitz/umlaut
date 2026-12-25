package schema

import (
	"errors"
	"net/url"
	"strings"
)

// previewPlaceholders are what a preview address may vary by (ADR 0058).
var previewPlaceholders = []string{"{token}", "{type}", "{id}", "{locale}"}

// CheckPreviewURL accepts an absolute http or https address that carries {token}. Placeholders
// may stand in the path, query or fragment only, so a record can never choose the host.
func CheckPreviewURL(template string) error {
	if !strings.Contains(template, "{token}") {
		return errors.New("must contain {token}")
	}
	rest := template
	for _, p := range previewPlaceholders {
		rest = strings.ReplaceAll(rest, p, "x")
	}
	if strings.ContainsAny(rest, "{}") {
		return errors.New("may use {token}, {type}, {id} and {locale} only")
	}
	u, err := url.Parse(rest)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("must be an absolute http or https address")
	}
	if _, after, _ := strings.Cut(template, "://"); strings.ContainsAny(after[:strings.IndexAny(after+"/", "/?#")], "{}") {
		return errors.New("the host cannot be a placeholder")
	}
	return nil
}
