package contracttest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

// RunHistory runs the shared delivery-history contract (ADR 0035, ADR 0074) on an implementation.
func RunHistory(t *testing.T, newStore func(t *testing.T) webhook.HistoryStore) {
	t.Helper()

	t.Run("History_UpsertsAndOrdersNewestFirstAndBoundsLimit", func(t *testing.T) {
		ctx := context.Background()
		s := newStore(t)
		base := time.Unix(0, time.Now().UTC().UnixNano())
		for i := 1; i <= 3; i++ {
			d := webhook.Delivery{
				ID: fmt.Sprintf("%019d-a", base.Add(time.Duration(i)*time.Second).UnixNano()), At: base.Add(time.Duration(i) * time.Second),
				Webhook: "receiver", Event: content.ChangePublished, Status: webhook.StatusDelivered, Attempts: 1,
			}
			if err := s.RecordDelivery(ctx, d); err != nil {
				t.Fatalf("RecordDelivery: %v", err)
			}
		}
		rows, err := s.RecentDeliveries(ctx, 10)
		if err != nil || len(rows) != 3 {
			t.Fatalf("RecentDeliveries = (%d, %v), want 3", len(rows), err)
		}
		if rows[0].Attempts != 1 || !rows[0].At.After(rows[1].At) {
			t.Fatalf("not newest first: %+v", rows)
		}
		// Update the middle delivery in place.
		mid := rows[1]
		mid.Status = webhook.StatusFailed
		mid.Attempts = 4
		mid.LastError = "receiver returned HTTP 503"
		if err = s.RecordDelivery(ctx, mid); err != nil {
			t.Fatal(err)
		}
		rows, err = s.RecentDeliveries(ctx, 10)
		if err != nil || len(rows) != 3 {
			t.Fatalf("upsert duplicated rows: (%d, %v)", len(rows), err)
		}
		if rows[1].Status != webhook.StatusFailed || rows[1].Attempts != 4 {
			t.Fatalf("middle row not updated: %+v", rows[1])
		}
		two, err := s.RecentDeliveries(ctx, 2)
		if err != nil || len(two) != 2 || two[0].ID != rows[0].ID {
			t.Fatalf("RecentDeliveries limit=2 = (%+v, %v)", two, err)
		}
	})

	t.Run("History_KeepsOnlyLatest100AndRedactsURLs", func(t *testing.T) {
		ctx := context.Background()
		s := newStore(t)
		base := time.Unix(0, time.Now().UTC().UnixNano())
		for i := int64(0); i < 115; i++ {
			id := webhook.NewDeliveryID(base.Add(time.Duration(i) * time.Nanosecond))
			if err := s.RecordDelivery(ctx, webhook.Delivery{
				ID: id, At: base.Add(time.Duration(i) * time.Nanosecond), Webhook: "w", Event: content.ChangePublished,
				Status: webhook.StatusDelivered, Attempts: 1,
			}); err != nil {
				t.Fatal(err)
			}
		}
		rows, err := s.RecentDeliveries(ctx, 0)
		if err != nil || len(rows) != 100 {
			t.Fatalf("RecentDeliveries(0) = (%d, %v), want 100", len(rows), err)
		}
		if !strings.Contains(rows[len(rows)-1].ID, fmt.Sprintf("%019d-", base.Add(15*time.Nanosecond).UnixNano())) {
			t.Fatalf("oldest retained row is not #15 of 0..114: %s", rows[len(rows)-1].ID)
		}
		if err = s.RecordDelivery(ctx, webhook.Delivery{
			ID: rows[0].ID, At: rows[0].At, Webhook: "w", Event: content.ChangePublished, Status: webhook.StatusFailed,
			Attempts: 4, LastError: `Post "https://secret-host.example.com/path?token=abc": timeout`,
		}); err != nil {
			t.Fatal(err)
		}
		rows, err = s.RecentDeliveries(ctx, 10)
		if err != nil || strings.Contains(rows[0].LastError, "secret-host") || !strings.Contains(rows[0].LastError, "[url]") {
			t.Fatalf("LastError URL not redacted: %+v (%v)", rows[0], err)
		}
	})
}
