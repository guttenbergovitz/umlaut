package sqlitestore

import (
	"context"
	"database/sql"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const publicSyncSchema = `CREATE TABLE IF NOT EXISTS public_sync_jobs (
	type         TEXT    NOT NULL,
	id           TEXT    NOT NULL,
	version      INTEGER NOT NULL,
	remove_public INTEGER NOT NULL,
	PRIMARY KEY (type, id)
)`

var _ content.PublicSyncRepository = (*Store)(nil)

func putPublicSyncTx(ctx context.Context, tx *sql.Tx, job content.PublicSyncJob) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO public_sync_jobs (type, id, version, remove_public) VALUES (?, ?, ?, ?)
		 ON CONFLICT(type, id) DO UPDATE SET version = excluded.version, remove_public = excluded.remove_public
		 WHERE excluded.version >= public_sync_jobs.version`,
		job.Type, job.ID, job.Version, boolToInt(job.Remove))
	if err != nil {
		return err
	}
	return nil
}

// PendingPublicSync implements content.PublicSyncRepository.
func (s *Store) PendingPublicSync(ctx context.Context, limit int) ([]content.PublicSyncJob, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT type, id, version, remove_public FROM public_sync_jobs ORDER BY type, id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []content.PublicSyncJob
	for rows.Next() {
		var j content.PublicSyncJob
		var remove int
		if err := rows.Scan(&j.Type, &j.ID, &j.Version, &remove); err != nil {
			return nil, err
		}
		j.Remove = remove != 0
		out = append(out, j)
	}
	return out, rows.Err()
}

// ClearPublicSync implements content.PublicSyncRepository.
func (s *Store) ClearPublicSync(ctx context.Context, jobs []content.PublicSyncJob) error {
	if len(jobs) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, j := range jobs {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM public_sync_jobs WHERE type = ? AND id = ? AND version <= ?`,
			j.Type, j.ID, j.Version); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PutPublicSync implements content.PublicSyncRepository.
func (s *Store) PutPublicSync(ctx context.Context, job content.PublicSyncJob) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO public_sync_jobs (type, id, version, remove_public) VALUES (?, ?, ?, ?)
		 ON CONFLICT(type, id) DO UPDATE SET version = excluded.version, remove_public = excluded.remove_public
		 WHERE excluded.version >= public_sync_jobs.version`,
		job.Type, job.ID, job.Version, boolToInt(job.Remove))
	return err
}
