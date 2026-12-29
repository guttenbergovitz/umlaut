package webhook

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/aws/aws-lambda-go/events"
)

// HandleSQSEvent adapts an AWS Lambda SQS batch to Consumer and returns the partial-batch failures
// for SQS redelivery (ADR 0074). Malformed envelopes are left for SQS redrive to the DLQ; receiver HTTP
// failures are retried up to Consumer.MaxAttempts and then recorded failed and acknowledged.
func HandleSQSEvent(ctx context.Context, ev events.SQSEvent, c *Consumer) events.SQSEventResponse {
	resp := events.SQSEventResponse{BatchItemFailures: []events.SQSBatchItemFailure{}}
	var msgs []Message
	for _, rec := range ev.Records {
		var env queueEnvelope
		if err := json.Unmarshal([]byte(rec.Body), &env); err != nil || env.Webhook == "" || env.DeliveryID == "" || len(env.Payload) == 0 {
			resp.BatchItemFailures = append(resp.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: rec.MessageId})
			continue
		}
		count := 1
		if raw := rec.Attributes["ApproximateReceiveCount"]; raw != "" {
			if n, convErr := strconv.Atoi(raw); convErr == nil && n > 0 {
				count = n
			}
		}
		msgs = append(msgs, Message{
			ID: rec.MessageId, DeliveryID: env.DeliveryID, Webhook: env.Webhook,
			Payload: env.Payload, ReceiveCount: count,
		})
	}
	retryIDs := c.Handle(ctx, msgs)
	failedSet := make(map[string]bool, len(retryIDs))
	for _, id := range retryIDs {
		failedSet[id] = true
	}
	for _, rec := range ev.Records {
		if failedSet[rec.MessageId] {
			resp.BatchItemFailures = append(resp.BatchItemFailures, events.SQSBatchItemFailure{ItemIdentifier: rec.MessageId})
		}
	}
	return resp
}
