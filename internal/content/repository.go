// Package content holds records and the rules for creating, reading and publishing them.
package content

import (
	"context"
	"errors"
)

// ErrNotFound is returned when a record does not exist or is hidden from the caller.
var ErrNotFound = errors.New("record not found")

// ErrUnknownType is returned when a collection is not in the content model.
var ErrUnknownType = errors.New("unknown content type")

// Record is one stored item of a collection.
type Record struct {
	ID        string
	Type      string
	Data      map[string]any
	Published bool
}

// Repository stores records. Implementations must be safe for concurrent use and
// must not hand out references to their internal data (ADR 0005). The contract is
// the same for every backend, so one test suite can run against each of them.
type Repository interface {
	// Insert stores a new record, assigns its ID, and returns the stored copy.
	Insert(ctx context.Context, rec Record) (Record, error)
	// Update replaces an existing record. It returns ErrNotFound if the ID is unknown.
	Update(ctx context.Context, rec Record) error
	// Get returns one record of the given type, or ErrNotFound.
	Get(ctx context.Context, typ, id string) (Record, error)
	// List returns every record of the given type, ordered by ID.
	List(ctx context.Context, typ string) ([]Record, error)
}
