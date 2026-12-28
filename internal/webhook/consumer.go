package webhook

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Message is one queued delivery extracted from an SQS message, independent of AWS SDK types.
type Message struct {
	ID           string
	DeliveryID   string
	Webhook      string
	Payload      json.RawMessage
	ReceiveCount int
}

// ConsumerOptions tunes the queue consumer's HTTP and retry policy.
type ConsumerOptions struct {
	MaxAttempts    int
	RequestTimeout time.Duration
	Client         *http.Client
}

// Consumer delivers one message per SQS redelivery (backoff comes from SQS visibility timeout) and
// reports which messages should be redelivered (ADR 0074).
type Consumer struct {
	set         *Set
	history     HistoryStore
	client      *http.Client
	maxAttempts int
}

// NewConsumer builds a consumer sharing config, history and HTTP delivery semantics with Local.
func NewConsumer(set *Set, history HistoryStore, opts ConsumerOptions) *Consumer {
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = defaultMaxAttempts
	}
	if opts.Client == nil {
		timeout := opts.RequestTimeout
		if timeout <= 0 {
			timeout = defaultRequestTimeout
		}
		opts.Client = &http.Client{Timeout: timeout}
	}
	return &Consumer{set: set, history: history, client: opts.Client, maxAttempts: opts.MaxAttempts}
}

// Handle processes every message and returns the IDs of messages to report as SQS batch item failures.
func (c *Consumer) Handle(ctx context.Context, msgs []Message) []string {
	var retryIDs []string
	for _, m := range msgs {
		if c.handleOne(ctx, m) {
			retryIDs = append(retryIDs, m.ID)
		}
	}
	return retryIDs
}

// handleOne returns true when the message should be redelivered by SQS.
func (c *Consumer) handleOne(ctx context.Context, m Message) bool {
	attempt := max(1, m.ReceiveCount)
	target, known := c.set.Get(m.Webhook)
	var payload Payload
	decErr := json.Unmarshal(m.Payload, &payload)
	if !known || decErr != nil || m.DeliveryID == "" {
		did := m.DeliveryID
		if did == "" {
			did = NewDeliveryID(time.Now())
		}
		reason := "unknown webhook configuration name"
		if decErr != nil || m.DeliveryID == "" {
			reason = "invalid webhook queue message"
		}
		c.record(ctx, Delivery{
			ID: did, At: time.Now().UTC(), Webhook: m.Webhook, Event: payload.Event,
			Status: StatusFailed, Attempts: attempt, LastError: reason,
		})
		// Poison or unknown messages are acknowledged so SQS does not retry them forever.
		return false
	}
	at, timeErr := time.Parse(time.RFC3339, payload.At)
	if timeErr != nil {
		at = time.Now().UTC()
	}
	row := Delivery{ID: m.DeliveryID, At: at.UTC(), Webhook: target.Name, Event: payload.Event, Attempts: attempt}
	sendErr := postOnce(ctx, c.client, target, m.Payload, m.DeliveryID)
	switch {
	case sendErr == nil:
		row.Status = StatusDelivered
		c.record(ctx, row)
		return false
	case attempt >= c.maxAttempts:
		row.Status = StatusFailed
		row.LastError = redactForTarget(sendErr.Error(), target)
		c.record(ctx, row)
		// Final attempt failed: record failed and acknowledge to stop redelivery.
		return false
	default:
		row.Status = StatusRetrying
		row.LastError = redactForTarget(sendErr.Error(), target)
		c.record(ctx, row)
		return true
	}
}

func (c *Consumer) record(ctx context.Context, d Delivery) {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = c.history.RecordDelivery(cctx, d)
}
