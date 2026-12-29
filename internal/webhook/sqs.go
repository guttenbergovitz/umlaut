package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// SQSAPI is the SQS client operation used for handoff. The AWS client satisfies it.
type SQSAPI interface {
	SendMessage(ctx context.Context, in *sqs.SendMessageInput, opts ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

// queueEnvelope is the SQS message body: config name and signed payload, never a URL or secret.
type queueEnvelope struct {
	DeliveryID string          `json:"delivery_id"`
	Webhook    string          `json:"webhook"`
	Payload    json.RawMessage `json:"payload"`
}

// SQSDispatcher hands off public-change events to an SQS queue synchronously, so the handoff completes
// before the Lambda HTTP handler returns (ADR 0074).
type SQSDispatcher struct {
	set      *Set
	api      SQSAPI
	queueURL string
	history  HistoryStore
	timeout  time.Duration
	now      func() time.Time
}

var _ content.ChangeNotifier = (*SQSDispatcher)(nil)

// NewSQS builds an SQS handoff notifier. history may be nil if handoff failures should only be returned.
func NewSQS(set *Set, api SQSAPI, queueURL string, history HistoryStore) (*SQSDispatcher, error) {
	if api == nil || queueURL == "" {
		return nil, errors.New("webhook SQS dispatcher needs an SQS client and a queue URL")
	}
	return &SQSDispatcher{set: set, api: api, queueURL: queueURL, history: history, timeout: 5 * time.Second, now: time.Now}, nil
}

// NotifyPublicChange sends one SQS message per matching webhook and waits for SQS acceptance.
func (d *SQSDispatcher) NotifyPublicChange(ctx context.Context, ev content.PublicChange) error {
	targets := d.set.TargetsFor(ev)
	if len(targets) == 0 {
		return nil
	}
	body, err := payloadBytes(ev)
	if err != nil {
		return err
	}
	var joined error
	for _, t := range targets {
		now := d.now().UTC()
		id := NewDeliveryID(now)
		envelope, encErr := json.Marshal(queueEnvelope{DeliveryID: id, Webhook: t.Name, Payload: json.RawMessage(body)})
		if encErr != nil {
			joined = errors.Join(joined, encErr)
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, d.timeout)
		_, sendErr := d.api.SendMessage(sctx, &sqs.SendMessageInput{
			QueueUrl:    aws.String(d.queueURL),
			MessageBody: aws.String(string(envelope)),
		})
		cancel()
		if sendErr != nil {
			joined = errors.Join(joined, fmt.Errorf("webhook %s queue handoff: %w", t.Name, sendErr))
			if d.history != nil {
				_ = d.history.RecordDelivery(ctx, Delivery{
					ID: id, At: now, Webhook: t.Name, Event: ev.Event, Status: StatusFailed, Attempts: 0,
					LastError: "queue handoff failed: " + redactForTarget(sendErr.Error(), t),
				})
			}
		}
	}
	return joined
}
