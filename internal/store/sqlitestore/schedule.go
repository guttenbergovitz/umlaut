package sqlitestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const (
	scheduleTableSchema = `CREATE TABLE IF NOT EXISTS schedules (
		type      TEXT NOT NULL,
		id        TEXT NOT NULL,
		due_at    TEXT NOT NULL,
		publish_at TEXT,
		expire_at TEXT,
		pinned_seq INTEGER NOT NULL,
		version   INTEGER NOT NULL,
		PRIMARY KEY (type, id)
	)`
	scheduleIndexSchema = `CREATE INDEX IF NOT EXISTS schedules_due ON schedules (due_at)`
)

func scheduleJSON(sc *content.Schedule) (sql.NullString, error) {
	if sc == nil {
		return sql.NullString{}, nil
	}
	b, err := json.Marshal(sc)
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode schedule: %w", err)
	}
	return sql.NullString{String: string(b), Valid: true}, nil
}

func parseScheduleJSON(ns sql.NullString) (*content.Schedule, error) {
	if !ns.Valid || ns.String == "" {
		return nil, nil
	}
	var sc content.Schedule
	if err := json.Unmarshal([]byte(ns.String), &sc); err != nil {
		return nil, fmt.Errorf("decode schedule: %w", err)
	}
	return &sc, nil
}

// syncScheduleTx keeps the due index row in the same transaction as the record write (ADR 0073).
func syncScheduleTx(ctx context.Context, tx *sql.Tx, rec content.Record) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM schedules WHERE type = ? AND id = ?`, rec.Type, rec.ID); err != nil {
		return fmt.Errorf("clear old schedule index row: %w", err)
	}
	due, ok := rec.Schedule.EarliestDue()
	if !ok {
		return nil
	}
	// Fixed 19-digit UnixNano sorts lexicographically in chronological order.
	dueKey := fmt.Sprintf("%019d", due.UTC().UnixNano())
	_, err := tx.ExecContext(ctx,
		`INSERT INTO schedules (type, id, due_at, publish_at, expire_at, pinned_seq, version) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rec.Type, rec.ID, dueKey, nullTime(rec.Schedule.PublishAt), nullTime(rec.Schedule.ExpireAt),
		rec.Schedule.PinnedSeq, rec.Schedule.Version)
	if err != nil {
		return fmt.Errorf("insert schedule index row: %w", err)
	}
	return nil
}

// DueSchedules returns due index rows without scanning the records table.
func (s *Store) DueSchedules(ctx context.Context, now time.Time, limit int) ([]content.ScheduleEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	upper := fmt.Sprintf("%019d", now.UTC().UnixNano())
	rows, err := s.db.QueryContext(ctx,
		`SELECT type, id, due_at, publish_at, expire_at, pinned_seq, version FROM schedules WHERE due_at <= ? ORDER BY due_at ASC LIMIT ?`,
		upper, limit)
	if err != nil {
		return nil, fmt.Errorf("query due schedules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []content.ScheduleEntry{}
	for rows.Next() {
		var e content.ScheduleEntry
		var dueNanos int64
		var dueKey string
		var pub, exp sql.NullString
		if err := rows.Scan(&e.Type, &e.ID, &dueKey, &pub, &exp, &e.PinnedSeq, &e.Version); err != nil {
			return nil, err
		}
		var convErr error
		dueNanos, convErr = strconv.ParseInt(dueKey, 10, 64)
		if convErr != nil {
			return nil, fmt.Errorf("parse schedule due key: %w", convErr)
		}
		e.DueAt = time.Unix(0, dueNanos).UTC()
		e.PublishAt = parseNullTime(pub)
		e.ExpireAt = parseNullTime(exp)
		out = append(out, e)
	}
	return out, rows.Err()
}

// DropScheduleEntry removes one index row without touching the record.
func (s *Store) DropScheduleEntry(ctx context.Context, typ, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM schedules WHERE type = ? AND id = ?`, typ, id)
	return err
}

var _ content.ScheduleRepository = (*Store)(nil)

// ApplyScheduleOutcome commits outcome in one transaction guarded by a compare-and-swap on the stored
// schedule JSON, so two overlapping workers cannot apply the same schedule twice.
func (s *Store) ApplyScheduleOutcome(ctx context.Context, typ, id string, expectedVersion int64, o content.ScheduleOutcome) (content.Record, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return content.Record{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var (
		schNS, dataNS, trNS, liveNS, firstNS, lastNS, liveTrNS sql.NullString
		pubInt                                                 int
	)
	err = tx.QueryRowContext(ctx,
		`SELECT schedule, data, translations, published, live, first_published_at, last_published_at, live_translations FROM records WHERE type = ? AND id = ?`,
		typ, id).Scan(&schNS, &dataNS, &trNS, &pubInt, &liveNS, &firstNS, &lastNS, &liveTrNS)
	if errors.Is(err, sql.ErrNoRows) {
		return content.Record{}, false, nil
	}
	if err != nil {
		return content.Record{}, false, err
	}
	storedSc, parseErr := parseScheduleJSON(schNS)
	if parseErr != nil || storedSc == nil || storedSc.Version != expectedVersion {
		return content.Record{}, false, nil
	}

	nextLive, nextFirst, nextLast, nextLiveTr := liveNS, firstNS, lastNS, liveTrNS
	nextPub := pubInt
	publication := false
	switch o.Kind {
	case content.SchedulePublish:
		liveStr, lerr := liveJSON(o.Data)
		if lerr != nil {
			return content.Record{}, false, lerr
		}
		liveTrJSON, trErr := nullTranslations(o.Translations)
		if trErr != nil {
			return content.Record{}, false, trErr
		}
		nextLive, nextLiveTr = liveStr, liveTrJSON
		if !firstNS.Valid {
			nextFirst = nullTime(&o.At)
		}
		nextLast = nullTime(&o.At)
		nextPub = 1
		publication = true
	case content.ScheduleExpire:
		nextPub = 0
		nextLive, nextLiveTr = sql.NullString{}, sql.NullString{}
	}

	schedStr, schErr := scheduleJSON(&o.NextSchedule)
	if schErr != nil {
		return content.Record{}, false, schErr
	}
	prevSchedRaw := ""
	if schNS.Valid {
		prevSchedRaw = schNS.String
	}
	res, updErr := tx.ExecContext(ctx,
		`UPDATE records SET published = ?, live = ?, first_published_at = ?, last_published_at = ?, live_translations = ?, schedule = ?
		 WHERE type = ? AND id = ? AND COALESCE(schedule, '') = ?`,
		nextPub, nextLive, nextFirst, nextLast, nextLiveTr, schedStr, typ, id, prevSchedRaw)
	if updErr != nil {
		return content.Record{}, false, updErr
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return content.Record{}, false, nil
	}

	if o.Claims != nil {
		if _, dErr := tx.ExecContext(ctx, `DELETE FROM slug_claims WHERE type = ? AND record_id = ?`, typ, id); dErr != nil {
			return content.Record{}, false, fmt.Errorf("release slug claims: %w", dErr)
		}
		if clErr := claimRows(ctx, tx, typ, id, o.Claims); clErr != nil {
			return content.Record{}, false, clErr
		}
	}

	var lastSeq int
	if qErr := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM revisions WHERE type = ? AND id = ?`, typ, id).Scan(&lastSeq); qErr != nil {
		return content.Record{}, false, qErr
	}
	if appErr := appendRevision(ctx, tx, typ, id, lastSeq+1, nextPub != 0, publication, dataNS.String, trNS, schedStr); appErr != nil {
		return content.Record{}, false, appErr
	}
	indexRec := content.Record{Type: typ, ID: id, Schedule: &o.NextSchedule}
	if syncErr := syncScheduleTx(ctx, tx, indexRec); syncErr != nil {
		return content.Record{}, false, syncErr
	}
	if o.Job != nil {
		if jobErr := putPublicSyncTx(ctx, tx, *o.Job); jobErr != nil {
			return content.Record{}, false, jobErr
		}
	}
	if cErr := tx.Commit(); cErr != nil {
		return content.Record{}, false, cErr
	}
	out, getErr := s.Get(ctx, typ, id)
	if getErr != nil {
		return content.Record{}, true, getErr
	}
	return out, true, nil
}
