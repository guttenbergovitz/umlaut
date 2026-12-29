// Package content holds records and the rules for creating, reading and publishing them.
package content

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned when a record does not exist or is hidden from the caller.
var ErrNotFound = errors.New("record not found")

// ErrSingletonExists is returned when a singleton type already has its record.
var ErrSingletonExists = errors.New("the singleton already has a record")

// ErrSlugClaimed is returned by SetSlugClaims when another record of the type holds the value.
var ErrSlugClaimed = errors.New("slug is already claimed")

// SlugClaimedError names the field whose value another record holds.
type SlugClaimedError struct{ Field string }

func (e *SlugClaimedError) Error() string { return ErrSlugClaimed.Error() + ": " + e.Field }

// Is makes errors.Is(err, ErrSlugClaimed) true for a SlugClaimedError.
func (e *SlugClaimedError) Is(target error) bool { return target == ErrSlugClaimed }

// ErrNotSingleton is returned when a singleton read names an ordinary type.
var ErrNotSingleton = errors.New("the type is not a singleton")

// ErrNotTrashed is returned when a purge names a record that is not in the trash (ADR 0078).
var ErrNotTrashed = errors.New("the record is not in the trash")

// ErrUnknownType is returned when a collection is not in the content model.
var ErrUnknownType = errors.New("unknown content type")

// ErrNoPublishedRevision is returned when discarding a record that was never published.
var ErrNoPublishedRevision = errors.New("no published revision to discard to")

// MaxRevisions bounds the history kept for one record. The latest published revision is
// kept even beyond the bound, so discard keeps working (ADR 0011).
const MaxRevisions = 100

// Revision is an immutable copy of a record's data and published flag (ADR 0011).
// Publication is true when the write made the record published: a publish, or an insert
// that is published. Discard returns to the data of the latest such revision.
type Revision struct {
	Seq         int
	Published   bool
	Publication bool
	Data        map[string]any
	// Translations are the draft translations at the time of the write (ADR 0056).
	Translations map[string]map[string]any
	CreatedAt    time.Time
	// Author is who wrote this version; empty for writes made before it was recorded.
	Author string
	// Schedule is the schedule state at the time of this revision (ADR 0046, ADR 0073); nil when unset.
	Schedule *Schedule
}

// Record is one stored item of a collection.
type Record struct {
	ID        string
	Type      string
	Data      map[string]any
	Published bool
	// Live is the data a public reader sees: the draft as it was at the last publish (ADR 0050).
	// It is nil when the record is not published.
	Live map[string]any
	// CreatedBy is the ID of the user who created the record; empty when no user did.
	CreatedBy string
	// FirstPublishedAt is the UTC time of the record's first publication (RFC 3339 on storage/wire).
	FirstPublishedAt *time.Time
	// LastPublishedAt is the UTC time of the record's most recent publication (RFC 3339 on storage/wire).
	LastPublishedAt *time.Time
	// DeletedAt is set when the record is moved to Trash (soft delete). Nil means active.
	DeletedAt *time.Time
	// UpdatedAt and UpdatedBy say when the record was last written and by whom (ADR 0064). The store
	// sets them on Insert and Update; a record not written since they were added has neither.
	UpdatedAt *time.Time
	UpdatedBy string
	// Review is the last request or decision about approving the record (ADR 0067).
	Review *Review
	// Translations stores per-locale overlay maps (fields mode) or full editions (document mode)
	// keyed by locale code (ADR 0032, ADR 0033).
	Translations map[string]map[string]any
	// LiveTranslations is what a public reader sees: the translations as they were at the last publish
	// (ADR 0056). It is nil when the record is not published.
	LiveTranslations map[string]map[string]any
	// Claims, when not nil, are the slug claims this write sets (field -> value). Insert and Update store
	// them in the same transaction as the record: a value another record holds refuses the whole write with a
	// SlugClaimedError, and then nothing changes. Nil leaves the record's claims as they are. Stored records
	// never carry Claims.
	Claims map[string]string
	// PublicSync, when not nil, records a pending public-copy job in the same transaction as this write
	// (ADR 0070). Like Claims, it is a write intent and stored records never carry it.
	PublicSync *PublicSyncJob
	// PublicPending is set on an API response when the change committed but its public snapshot copy
	// still awaits confirmation (ADR 0070). It is never persisted.
	PublicPending bool
	// Schedule holds publication/expiry deadlines and the pinned draft revision (ADR 0046, ADR 0073).
	// It is stored on the record (and copied into revisions) separately from user data fields.
	Schedule *Schedule
}

// public is the record as a public reader sees it: its live version in place of the draft.
// Publishes says whether writing next over prev publishes it: it makes the record published, or
// publishes a published record again.
func Publishes(prev, next Record) bool {
	if !next.Published {
		return false
	}
	if !prev.Published {
		return true
	}
	return next.LastPublishedAt != nil &&
		(prev.LastPublishedAt == nil || !next.LastPublishedAt.Equal(*prev.LastPublishedAt))
}

func (r Record) public() Record {
	r.Data = r.Live
	r.Translations = r.LiveTranslations
	return r
}

// Repository stores records. Implementations must be safe for concurrent use and
// must not hand out references to their internal data (ADR 0005). The contract is
// the same for every backend, so one test suite can run against each of them.
type Repository interface {
	// Insert stores a new record, assigns its ID, and returns the stored copy.
	Insert(ctx context.Context, rec Record) (Record, error)
	// InsertSingleton stores the one record of a singleton type. It returns
	// ErrSingletonExists if the type already has a record; the check and the insert are atomic.
	InsertSingleton(ctx context.Context, rec Record) (Record, error)
	// Delete removes a record and its revisions. It returns ErrNotFound if the ID is unknown.
	Delete(ctx context.Context, typ, id string) error
	// Update replaces an existing record. It returns ErrNotFound if the ID is unknown.
	Update(ctx context.Context, rec Record) error
	// Get returns one record of the given type, or ErrNotFound.
	Get(ctx context.Context, typ, id string) (Record, error)
	// List returns every record of the given type, ordered by ID.
	List(ctx context.Context, typ string) ([]Record, error)
	// SetSlugClaims replaces the slug claims of one record with claims (field -> value). A value
	// that another record of the type holds is refused with a SlugClaimedError, and then no
	// claim changes. Delete releases a record's claims.
	SetSlugClaims(ctx context.Context, typ, id string, claims map[string]string) error
	// SlugOwner returns the ID of the record that holds a claim, or ErrNotFound.
	SlugOwner(ctx context.Context, typ, field, value string) (string, error)
	// Revisions returns the kept revisions of one record, oldest first. Every Insert and
	// Update appends one. It returns ErrNotFound if the record does not exist.
	Revisions(ctx context.Context, typ, id string) ([]Revision, error)
}
