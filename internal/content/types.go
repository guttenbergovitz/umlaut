package content

import (
	"slices"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// TypeNames lists the content types of the model in name order.
func (s *Service) TypeNames() []string {
	names := make([]string, 0, len(s.model.Collections))
	for name := range s.model.Collections {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Model returns the content model backing the service.
func (s *Service) Model() *schema.Model { return s.model }

// Type returns the definition of one content type. It refuses an unknown type with
// ErrUnknownType.
func (s *Service) Type(typ string) (schema.Collection, error) {
	return s.collection(typ)
}
