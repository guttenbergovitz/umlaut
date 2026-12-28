package content

import "context"

// PublicSyncJob is a durable pending marker for public snapshot work (ADR 0070). It is written in the
// same repository transaction as the record change and cleared only after the public copy confirms it.
type PublicSyncJob struct {
	Type    string
	ID      string
	Version int64
	Remove  bool
}

// PublicSyncRepository tracks pending public copy jobs alongside record writes.
type PublicSyncRepository interface {
	// PendingPublicSync returns pending jobs ordered by type and ID, up to limit.
	PendingPublicSync(ctx context.Context, limit int) ([]PublicSyncJob, error)
	// ClearPublicSync deletes only jobs whose stored version is not newer than the given job's version.
	ClearPublicSync(ctx context.Context, jobs []PublicSyncJob) error
	// PutPublicSync records a pending job on its own, for removals that have no record row left.
	PutPublicSync(ctx context.Context, job PublicSyncJob) error
}

// DeltaChange is one record-level change to apply to the public copy. A nil Record removes the public
// objects of ID; a non-nil Record carries its public form.
type DeltaChange struct {
	ID      string
	Record  *Record
	Version int64
}

// DeltaPublisher writes only the changed records and their public index/metadata (ADR 0070).
type DeltaPublisher interface {
	Publisher
	ApplyDelta(ctx context.Context, typ string, changes []DeltaChange) error
}
