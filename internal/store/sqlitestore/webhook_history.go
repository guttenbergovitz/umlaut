package sqlitestore

import (
	"context"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

const webhookHistorySchema = `CREATE TABLE IF NOT EXISTS webhook_deliveries (
	id         TEXT PRIMARY KEY,
	at         TEXT NOT NULL,
	webhook    TEXT NOT NULL,
	event      TEXT NOT NULL,
	status     TEXT NOT NULL,
	attempts   INTEGER NOT NULL,
	last_error TEXT NOT NULL
)`

type webhookHistory struct{ store *Store }

// WebhookHistory returns the bounded delivery history of ADR 0035/0074 backed by SQLite.
func (s *Store) WebhookHistory() webhook.HistoryStore { return webhookHistory{s} }

// RecordDelivery inserts or updates a delivery row and prunes rows beyond HistoryLimit.
func (h webhookHistory) RecordDelivery(ctx context.Context, d webhook.Delivery) error {
	d.LastError = webhook.RedactError(d.LastError)
	tx, err := h.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO webhook_deliveries (id, at, webhook, event, status, attempts, last_error) VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET status = excluded.status, attempts = excluded.attempts, last_error = excluded.last_error`,
		d.ID, d.At.UTC().Format(time.RFC3339Nano), d.Webhook, d.Event, d.Status, d.Attempts, d.LastError); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM webhook_deliveries WHERE id NOT IN (SELECT id FROM webhook_deliveries ORDER BY id DESC LIMIT ?)`,
		webhook.HistoryLimit); err != nil {
		return err
	}
	return tx.Commit()
}

// RecentDeliveries returns newest deliveries first, up to limit (at most HistoryLimit).
func (h webhookHistory) RecentDeliveries(ctx context.Context, limit int) ([]webhook.Delivery, error) {
	if limit <= 0 || limit > webhook.HistoryLimit {
		limit = webhook.HistoryLimit
	}
	rows, err := h.store.db.QueryContext(ctx,
		`SELECT id, at, webhook, event, status, attempts, last_error FROM webhook_deliveries ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []webhook.Delivery{}
	for rows.Next() {
		var d webhook.Delivery
		var at string
		if err := rows.Scan(&d.ID, &at, &d.Webhook, &d.Event, &d.Status, &d.Attempts, &d.LastError); err != nil {
			return nil, err
		}
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, err
		}
		d.At = t.UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}
