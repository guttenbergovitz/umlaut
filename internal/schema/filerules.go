package schema

import (
	"fmt"
	"slices"
	"strings"
)

// FileFormats maps what accept can list to the type the library recognises (ADR 0049).
var FileFormats = map[string]string{
	"jpg": "image/jpeg", "png": "image/png", "gif": "image/gif", "webp": "image/webp",
	"avif": "image/avif", "svg": "image/svg+xml", "pdf": "application/pdf",
}

// Accepts reports whether a file of this type may be chosen; a field without accept takes any.
func (f Field) Accepts(mime string) bool {
	return len(f.Accept) == 0 || slices.ContainsFunc(f.Accept, func(ext string) bool { return FileFormats[ext] == mime })
}

func checkAccept(cname, fname string, f Field) error {
	if f.Accept == nil {
		return nil
	}
	at := fmt.Sprintf("collection %s field %s", cname, fname)
	if !f.IsMediaRef() || len(f.Accept) == 0 {
		return fmt.Errorf("%s: accept lists the formats of an image or file field", at)
	}
	for _, ext := range f.Accept {
		mime, ok := FileFormats[ext]
		switch {
		case !ok:
			return fmt.Errorf("%s: accept %q is not one of jpg, png, gif, webp, avif, svg, pdf", at, ext)
		case f.Type == Image && !strings.HasPrefix(mime, "image/"):
			return fmt.Errorf("%s: an image field cannot accept %s", at, ext)
		}
	}
	return nil
}
