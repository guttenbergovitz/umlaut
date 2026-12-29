package dynamostore

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const schedulePartition = "schedule"

func (s *Store) scheduleTable() string { return s.prefix + "_schedules" }

func scheduleSK(due time.Time, typ, id string) string {
	return fmt.Sprintf("%019d#%s#%s", due.UTC().UnixNano(), typ, id)
}

func scheduleEntryMap(e content.ScheduleEntry) map[string]types.AttributeValue {
	m := map[string]types.AttributeValue{
		"pk":         sval(schedulePartition),
		"id":         sval(scheduleSK(e.DueAt, e.Type, e.ID)),
		"typ":        sval(e.Type),
		"rid":        sval(e.ID),
		"due_at":     sval(e.DueAt.UTC().Format(time.RFC3339Nano)),
		"pinned_seq": &types.AttributeValueMemberN{Value: strconv.Itoa(e.PinnedSeq)},
		"version":    &types.AttributeValueMemberN{Value: strconv.FormatInt(e.Version, 10)},
	}
	if e.PublishAt != nil {
		m["publish_at"] = sval(e.PublishAt.UTC().Format(time.RFC3339Nano))
	}
	if e.ExpireAt != nil {
		m["expire_at"] = sval(e.ExpireAt.UTC().Format(time.RFC3339Nano))
	}
	return m
}

func entryFromSchedule(typ, id string, sc *content.Schedule) (content.ScheduleEntry, bool) {
	due, ok := sc.EarliestDue()
	if !ok {
		return content.ScheduleEntry{}, false
	}
	return content.ScheduleEntry{
		Type: typ, ID: id, DueAt: due, PublishAt: sc.PublishAt, ExpireAt: sc.ExpireAt,
		PinnedSeq: sc.PinnedSeq, Version: sc.Version,
	}, true
}

// scheduleTxItems returns TransactWriteItems that keep the due-index item in sync with old and new
// Schedule values. Delete and Put items live in the shared schedule table (cross-table transaction).
func (s *Store) scheduleTxItems(oldSc, newSc *content.Schedule, typ, id string) []types.TransactWriteItem {
	oldKey, newKey := "", ""
	if e, ok := entryFromSchedule(typ, id, oldSc); ok {
		oldKey = scheduleSK(e.DueAt, typ, id)
	}
	var out []types.TransactWriteItem
	table := str(s.scheduleTable())
	if newE, ok := entryFromSchedule(typ, id, newSc); ok {
		newKey = scheduleSK(newE.DueAt, typ, id)
		out = append(out, types.TransactWriteItem{Put: &types.Put{
			TableName:                 table,
			Item:                      scheduleEntryMap(newE),
			ConditionExpression:       str("attribute_not_exists(id) OR version <= :sv"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":sv": &types.AttributeValueMemberN{Value: strconv.FormatInt(newE.Version, 10)}},
		}})
	}
	if oldKey != "" && oldKey != newKey {
		out = append(out, types.TransactWriteItem{Delete: &types.Delete{
			TableName: table,
			Key:       map[string]types.AttributeValue{"pk": sval(schedulePartition), "id": sval(oldKey)},
		}})
	}
	return out
}

func decodeScheduleEntry(it map[string]types.AttributeValue) (content.ScheduleEntry, error) {
	e := content.ScheduleEntry{
		Type:      attrS(it, "typ"),
		ID:        attrS(it, "rid"),
		PublishAt: parseAttrTime(it, "publish_at"),
		ExpireAt:  parseAttrTime(it, "expire_at"),
	}
	due, ok := it["due_at"].(*types.AttributeValueMemberS)
	if ok {
		t, err := time.Parse(time.RFC3339Nano, due.Value)
		if err != nil {
			return e, err
		}
		e.DueAt = t.UTC()
	}
	if v, ok := it["version"].(*types.AttributeValueMemberN); ok {
		ver, err := strconv.ParseInt(v.Value, 10, 64)
		if err != nil {
			return e, err
		}
		e.Version = ver
	}
	if p, ok := it["pinned_seq"].(*types.AttributeValueMemberN); ok {
		seq, _ := strconv.Atoi(p.Value)
		e.PinnedSeq = seq
	}
	return e, nil
}

// DueSchedules queries the shared schedule table partition by time-prefixed sort key — one Query, no Scan.
func (s *Store) DueSchedules(ctx context.Context, now time.Time, limit int) ([]content.ScheduleEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	upper := fmt.Sprintf("%019d#", now.UTC().UnixNano()+1)
	out := make([]content.ScheduleEntry, 0, limit)
	in := &dynamodb.QueryInput{
		TableName:                 str(s.scheduleTable()),
		KeyConditionExpression:    str("pk = :pk AND id < :upper"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":pk": sval(schedulePartition), ":upper": sval(upper)},
		Limit:                     aws.Int32(int32(limit)),
	}
	for {
		page, err := s.api.Query(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("query due schedules: %w", err)
		}
		for _, it := range page.Items {
			e, decErr := decodeScheduleEntry(it)
			if decErr != nil {
				return nil, decErr
			}
			out = append(out, e)
			if len(out) >= limit {
				return out, nil
			}
		}
		if len(page.LastEvaluatedKey) == 0 {
			return out, nil
		}
		in.ExclusiveStartKey = page.LastEvaluatedKey
	}
}

// DropScheduleEntry removes an orphaned index row when the record is already gone.
func (s *Store) DropScheduleEntry(ctx context.Context, typ, id string) error {
	in := &dynamodb.QueryInput{
		TableName:              str(s.scheduleTable()),
		KeyConditionExpression: str("pk = :pk"),
		FilterExpression:       str("typ = :t AND rid = :r"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk": sval(schedulePartition), ":t": sval(typ), ":r": sval(id),
		},
	}
	page, err := s.api.Query(ctx, in)
	if err != nil {
		return fmt.Errorf("find schedule index row to drop: %w", err)
	}
	for _, it := range page.Items {
		if _, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
			TableName: str(s.scheduleTable()),
			Key:       map[string]types.AttributeValue{"pk": sval(schedulePartition), "id": it["id"]},
		}); err != nil {
			return err
		}
	}
	return nil
}

var _ content.ScheduleRepository = (*Store)(nil)

// ApplyScheduleOutcome commits outcome in one cross-table DynamoDB transaction guarded by
// schedule_version on the record item, so overlapping workers apply a schedule at most once.
func (s *Store) ApplyScheduleOutcome(ctx context.Context, typ, id string, expectedVersion int64, o content.ScheduleOutcome) (content.Record, bool, error) {
	for range maxAttempts {
		old, err := s.Get(ctx, typ, id)
		if errors.Is(err, content.ErrNotFound) {
			return content.Record{}, false, nil
		}
		if err != nil {
			return content.Record{}, false, err
		}
		if old.Schedule == nil || old.Schedule.Version != expectedVersion {
			return content.Record{}, false, nil
		}
		next := old
		o.ApplyToRecord(&next)
		it, itErr := s.item(next)
		if itErr != nil {
			return content.Record{}, false, itErr
		}
		seq, seqErr := s.nextSeq(ctx, typ, id)
		if seqErr != nil {
			return content.Record{}, false, seqErr
		}
		rev, revErr := revisionItem(ctx, next, seq, content.Publishes(old, next))
		if revErr != nil {
			return content.Record{}, false, revErr
		}
		txItems := []types.TransactWriteItem{
			{Put: &types.Put{
				TableName:                 str(s.table(typ)),
				Item:                      it,
				ConditionExpression:       str("attribute_exists(id) AND schedule_version = :sv"),
				ExpressionAttributeValues: map[string]types.AttributeValue{":sv": &types.AttributeValueMemberN{Value: strconv.FormatInt(expectedVersion, 10)}},
			}},
			{Put: &types.Put{TableName: str(s.table(typ)), Item: rev, ConditionExpression: str("attribute_not_exists(id)")}},
		}
		txItems = append(txItems, s.scheduleTxItems(old.Schedule, next.Schedule, typ, id)...)
		if o.Job != nil {
			txItems = append(txItems, jobPut(s.table(typ), o.Job))
		}
		claimsAt, claimField := len(txItems), map[int]string{}
		if o.Claims != nil {
			prev, prevErr := s.recordClaims(ctx, typ, id)
			if prevErr != nil {
				return content.Record{}, false, prevErr
			}
			items, putField, claimErr := claimWrites(str(s.table(typ)), typ, id, prev, o.Claims)
			if claimErr != nil {
				return content.Record{}, false, claimErr
			}
			txItems, claimField = append(txItems, items...), putField
		}
		_, txErr := s.api.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: txItems})
		if txErr == nil {
			// Retention pruning is best-effort after the committed transaction (as elsewhere in the store).
			_ = s.prune(ctx, typ, id)
			return next, true, nil
		}
		at := failedIndex(txErr)
		if at == 0 {
			// Record schedule_version moved on: another worker, publish or cancel already handled it.
			return content.Record{}, false, nil
		}
		if f, ok := claimField[at-claimsAt]; ok {
			return content.Record{}, false, &content.SlugClaimedError{Field: f}
		}
		if at > 0 {
			continue
		}
		return content.Record{}, false, fmt.Errorf("apply scheduled outcome for %s: %w", id, txErr)
	}
	return content.Record{}, false, fmt.Errorf("apply scheduled outcome for %s: too many concurrent writes", id)
}

func (s *Store) ensureScheduleTable(ctx context.Context) error {
	_, err := s.api.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:   str(s.scheduleTable()),
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: str("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: str("id"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: baseKeySchema(),
	})
	var inUse *types.ResourceInUseException
	if err != nil && !errors.As(err, &inUse) {
		return fmt.Errorf("create table %s: %w", s.scheduleTable(), err)
	}
	return waitTable(ctx, s.api, s.scheduleTable())
}
