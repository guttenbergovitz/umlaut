package dynamostore

import (
	"context"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

const webhookHistoryPartition = "webhookhistory"

type webhookHistory struct{ store *IdentityStore }

// WebhookHistory returns the bounded delivery history stored as items in the identity table (ADR 0074).
func (s *IdentityStore) WebhookHistory() webhook.HistoryStore { return webhookHistory{s} }

// RecordDelivery writes one item keyed by the sortable delivery ID and prunes items beyond the latest 100.
func (h webhookHistory) RecordDelivery(ctx context.Context, d webhook.Delivery) error {
	d.LastError = webhook.RedactError(d.LastError)
	out, err := h.store.api.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: str(h.store.table),
		Item: map[string]types.AttributeValue{
			"pk":         sval(webhookHistoryPartition),
			"sk":         sval(d.ID),
			"at":         sval(d.At.UTC().Format(time.RFC3339Nano)),
			"webhook":    sval(d.Webhook),
			"event":      sval(d.Event),
			"status":     sval(d.Status),
			"attempts":   &types.AttributeValueMemberN{Value: strconv.Itoa(d.Attempts)},
			"last_error": sval(d.LastError),
		},
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return err
	}
	if len(out.Attributes) == 0 {
		// New delivery row: prune anything beyond the newest HistoryLimit. Update-in-place retries
		// do not pay for a pruning query.
		extra, qerr := h.store.queryPartition(ctx, webhookHistoryPartition, "", true, webhook.HistoryLimit+1)
		if qerr != nil {
			return qerr
		}
		if len(extra) > webhook.HistoryLimit {
			keys := make([]map[string]types.AttributeValue, 0, len(extra)-webhook.HistoryLimit)
			for _, it := range extra[webhook.HistoryLimit:] {
				keys = append(keys, map[string]types.AttributeValue{"pk": sval(webhookHistoryPartition), "sk": it["sk"]})
			}
			if err := h.store.deleteKeys(ctx, keys); err != nil {
				return err
			}
		}
	}
	return nil
}

// RecentDeliveries returns newest deliveries first with one partition Query (no Scan).
func (h webhookHistory) RecentDeliveries(ctx context.Context, limit int) ([]webhook.Delivery, error) {
	if limit <= 0 || limit > webhook.HistoryLimit {
		limit = webhook.HistoryLimit
	}
	items, err := h.store.queryPartition(ctx, webhookHistoryPartition, "", true, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]webhook.Delivery, 0, len(items))
	for _, it := range items {
		ver, _ := strconv.Atoi(nValue(it, "attempts"))
		at, _ := time.Parse(time.RFC3339Nano, attrS(it, "at"))
		out = append(out, webhook.Delivery{
			ID: attrS(it, "sk"), At: at.UTC(), Webhook: attrS(it, "webhook"), Event: attrS(it, "event"),
			Status: attrS(it, "status"), Attempts: ver, LastError: attrS(it, "last_error"),
		})
	}
	return out, nil
}

func nValue(it map[string]types.AttributeValue, name string) string {
	if n, ok := it[name].(*types.AttributeValueMemberN); ok {
		return n.Value
	}
	return "0"
}
