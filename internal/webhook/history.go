package webhook

import (
	"context"
	"crypto/rand"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Delivery statuses shown on the read-only history page (ADR 0035).
const (
	StatusDelivered = "delivered"
	StatusRetrying  = "retrying"
	StatusFailed    = "failed"

	// HistoryLimit is the maximum number of delivery records kept (ADR 0035).
	HistoryLimit = 100
)

// Delivery is one delivery to one webhook. It deliberately has no target URL, body or signature.
type Delivery struct {
	ID        string
	At        time.Time
	Webhook   string
	Event     string
	Status    string
	Attempts  int
	LastError string
}

// HistoryStore stores the latest bounded delivery history, newest first.
type HistoryStore interface {
	// RecordDelivery inserts or updates the delivery record with the same ID.
	RecordDelivery(ctx context.Context, d Delivery) error
	// RecentDeliveries returns up to min(limit, HistoryLimit) newest delivery rows (limit <= 0 means 100).
	RecentDeliveries(ctx context.Context, limit int) ([]Delivery, error)
}

var urlPattern = regexp.MustCompile(`https?://[^\s"'<>]+`)

// RedactError replaces every URL in an error message with [url] and bounds its length.
func RedactError(msg string) string {
	cleaned := urlPattern.ReplaceAllString(msg, "[url]")
	if len(cleaned) > 400 {
		cleaned = cleaned[:400] + "..."
	}
	return cleaned
}

func redactForTarget(msg string, t Target) string {
	if t.Secret != "" {
		msg = strings.ReplaceAll(msg, t.Secret, "[secret]")
	}
	if t.URL != "" {
		msg = strings.ReplaceAll(msg, t.URL, "[url]")
	}
	return RedactError(msg)
}

// NewDeliveryID returns a time-ordered unique ID. Its leading 19-digit nanosecond timestamp makes
// lexicographic order chronological order (same convention as form submission keys).
func NewDeliveryID(now time.Time) string {
	return fmt.Sprintf("%019d-%s", now.UTC().UnixNano(), rand.Text())
}

func limitBound(limit int) int {
	if limit <= 0 || limit > HistoryLimit {
		return HistoryLimit
	}
	return limit
}

// MemoryHistory is an in-memory HistoryStore for development and tests. Safe for concurrent use.
type MemoryHistory struct {
	mu   sync.Mutex
	byID map[string]Delivery
}

// NewMemoryHistory returns an empty bounded in-memory history.
func NewMemoryHistory() *MemoryHistory {
	return &MemoryHistory{byID: make(map[string]Delivery)}
}

// RecordDelivery inserts or updates a delivery row and keeps at most HistoryLimit rows.
func (h *MemoryHistory) RecordDelivery(ctx context.Context, d Delivery) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	d.LastError = RedactError(d.LastError)
	h.byID[d.ID] = d
	if len(h.byID) > HistoryLimit {
		ids := make([]string, 0, len(h.byID))
		for id := range h.byID {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids[:len(ids)-HistoryLimit] {
			delete(h.byID, id)
		}
	}
	return nil
}

// RecentDeliveries returns newest deliveries first.
func (h *MemoryHistory) RecentDeliveries(ctx context.Context, limit int) ([]Delivery, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Delivery, 0, len(h.byID))
	for _, d := range h.byID {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Delivery) int { return strings.Compare(b.ID, a.ID) })
	bound := limitBound(limit)
	if len(out) > bound {
		out = out[:bound]
	}
	return out, nil
}
