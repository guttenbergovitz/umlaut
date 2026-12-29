package dynamostore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// Partitions that share a collection's table with the records (partition "r").
const (
	// revPartition holds revisions; the sort key is the record ID, '#' and the zero-padded sequence number.
	revPartition = "rev"
	// seqPartition holds one item per record, attribute n: the last revision sequence number.
	seqPartition = "seq"
	// singletonPartition holds one item per singleton type, so creating its record is checked atomically.
	singletonPartition = "singleton"
	// maxAttempts bounds the retries when a concurrent write changes a record between read and write.
	maxAttempts = 5
)

// failedIndex is the position of the first item of a cancelled transaction whose condition failed, or -1.
func failedIndex(err error) int {
	var canceled *types.TransactionCanceledException
	if !errors.As(err, &canceled) {
		return -1
	}
	for i, r := range canceled.CancellationReasons {
		if aws.ToString(r.Code) == "ConditionalCheckFailed" {
			return i
		}
	}
	return -1
}

// revKey is the sort key of revision seq of record id. Zero padding makes sort order sequence order.
func revKey(id string, seq int) string { return fmt.Sprintf("%s#%010d", id, seq) }

func boolAV(b bool) types.AttributeValue { return &types.AttributeValueMemberBOOL{Value: b} }

func attrB(it map[string]types.AttributeValue, name string) bool {
	b, ok := it[name].(*types.AttributeValueMemberBOOL)
	return ok && b.Value
}

func attrN(it map[string]types.AttributeValue, name string) (int, error) {
	n, ok := it[name].(*types.AttributeValueMemberN)
	if !ok {
		return 0, fmt.Errorf("attribute %s is not a number", name)
	}
	return strconv.Atoi(n.Value)
}

// revisionItem is the revision of rec at sequence seq. publication marks a write that made the record published.
func revisionItem(ctx context.Context, rec content.Record, seq int, publication bool) (map[string]types.AttributeValue, error) {
	data, err := json.Marshal(rec.Data)
	if err != nil {
		return nil, fmt.Errorf("encode revision of %s: %w", rec.ID, err)
	}
	out := map[string]types.AttributeValue{
		"pk":          sval(revPartition),
		"id":          sval(revKey(rec.ID, seq)),
		"record":      sval(rec.ID),
		"seq":         &types.AttributeValueMemberN{Value: strconv.Itoa(seq)},
		"doc":         sval(string(data)),
		"published":   boolAV(rec.Published),
		"publication": boolAV(publication),
		"at":          sval(time.Now().UTC().Format(time.RFC3339Nano)),
	}
	if author := content.Actor(ctx); author != "" {
		out["author"] = sval(author)
	}
	if len(rec.Translations) > 0 {
		tr, err := json.Marshal(rec.Translations)
		if err != nil {
			return nil, fmt.Errorf("encode translations of revision of %s: %w", rec.ID, err)
		}
		out["translations"] = sval(string(tr))
	}
	if rec.Schedule != nil {
		sch, schErr := json.Marshal(rec.Schedule)
		if schErr != nil {
			return nil, fmt.Errorf("encode revision schedule of %s: %w", rec.ID, schErr)
		}
		out["schedule"] = sval(string(sch))
	}
	return out, nil
}

// revisionItems returns the revisions of one record, oldest first.
func (s *Store) revisionItems(ctx context.Context, typ, id string) ([]map[string]types.AttributeValue, error) {
	var out []map[string]types.AttributeValue
	in := &dynamodb.QueryInput{
		TableName:              str(s.table(typ)),
		KeyConditionExpression: str("pk = :pk AND begins_with(id, :prefix)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk":     sval(revPartition),
			":prefix": sval(id + "#"),
		},
		ScanIndexForward: boolPtr(true),
	}
	for {
		page, err := s.api.Query(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("list revisions of %s: %w", id, err)
		}
		out = append(out, page.Items...)
		if page.LastEvaluatedKey == nil {
			return out, nil
		}
		in.ExclusiveStartKey = page.LastEvaluatedKey
	}
}

// nextSeq advances the record's sequence counter and returns the new value.
func (s *Store) nextSeq(ctx context.Context, typ, id string) (int, error) {
	out, err := s.api.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 str(s.table(typ)),
		Key:                       map[string]types.AttributeValue{"pk": sval(seqPartition), "id": sval(id)},
		UpdateExpression:          str("ADD #n :one"),
		ExpressionAttributeNames:  map[string]string{"#n": "n"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":one": &types.AttributeValueMemberN{Value: "1"}},
		ReturnValues:              types.ReturnValueUpdatedNew,
	})
	if err != nil {
		return 0, fmt.Errorf("advance revision of %s: %w", id, err)
	}
	return attrN(out.Attributes, "n")
}

// create stores a new record with its first revision, in one transaction. A singleton type also takes its
// marker, which is what makes a second singleton record impossible.
func (s *Store) create(ctx context.Context, rec content.Record, singleton bool) (content.Record, error) {
	content.Stamp(ctx, &rec)
	if _, ok := s.model.Collections[rec.Type]; !ok {
		return content.Record{}, content.ErrUnknownType
	}
	id, err := newID()
	if err != nil {
		return content.Record{}, err
	}
	rec.ID = id
	it, err := s.item(rec)
	if err != nil {
		return content.Record{}, err
	}
	rev, err := revisionItem(ctx, rec, 1, rec.Published)
	if err != nil {
		return content.Record{}, err
	}
	table := str(s.table(rec.Type))
	var items []types.TransactWriteItem
	if singleton {
		items = append(items, types.TransactWriteItem{Put: &types.Put{
			TableName:           table,
			Item:                map[string]types.AttributeValue{"pk": sval(singletonPartition), "id": sval(rec.Type)},
			ConditionExpression: str("attribute_not_exists(id)"),
		}})
	}
	items = append(items,
		types.TransactWriteItem{Put: &types.Put{TableName: table, Item: it, ConditionExpression: str("attribute_not_exists(id)")}},
		types.TransactWriteItem{Put: &types.Put{TableName: table, Item: map[string]types.AttributeValue{
			"pk": sval(seqPartition), "id": sval(id), "n": &types.AttributeValueMemberN{Value: "1"},
		}}},
		types.TransactWriteItem{Put: &types.Put{TableName: table, Item: rev}},
	)
	// The claims are part of the transaction: a claim another record holds cancels the whole create.
	fields := slices.Sorted(maps.Keys(rec.Claims))
	claimsAt := len(items)
	for _, field := range fields {
		items = append(items, types.TransactWriteItem{Put: &types.Put{
			TableName: table,
			Item: map[string]types.AttributeValue{
				"pk": sval("claim"), "id": sval(claimKey(rec.Type, field, rec.Claims[field])), "rid": sval(id),
			},
			ConditionExpression: str("attribute_not_exists(id)"),
		}})
	}
	if len(fields) > 0 {
		body, merr := json.Marshal(rec.Claims)
		if merr != nil {
			return content.Record{}, fmt.Errorf("encode claims of %s: %w", id, merr)
		}
		items = append(items, types.TransactWriteItem{Put: &types.Put{TableName: table, Item: map[string]types.AttributeValue{
			"pk": sval("claims"), "id": sval(recordClaimsKey(rec.Type, id)), "claims": sval(string(body)),
		}}})
	}
	if rec.PublicSync != nil {
		items = append(items, jobPut(s.table(rec.Type), rec.PublicSync))
	}
	items = append(items, s.scheduleTxItems(nil, rec.Schedule, rec.Type, rec.ID)...)
	_, err = s.api.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: items})
	if singleton && transactionFailed(err, 0) {
		return content.Record{}, content.ErrSingletonExists
	}
	if at := failedIndex(err); at >= claimsAt && at < claimsAt+len(fields) {
		return content.Record{}, &content.SlugClaimedError{Field: fields[at-claimsAt]}
	}
	if err != nil {
		return content.Record{}, fmt.Errorf("create record: %w", err)
	}
	return rec, nil
}

// Insert stores a new record with its first revision.
func (s *Store) Insert(ctx context.Context, rec content.Record) (content.Record, error) {
	return s.create(ctx, rec, false)
}

// InsertSingleton stores the one record of a singleton type. It returns content.ErrSingletonExists when the
// type already has one.
func (s *Store) InsertSingleton(ctx context.Context, rec content.Record) (content.Record, error) {
	return s.create(ctx, rec, true)
}

// Update replaces a record and appends a revision. The record write is conditional on its published flag as
// it was read, so a concurrent publish is not lost: the update reads again and retries.
func (s *Store) Update(ctx context.Context, rec content.Record) error {
	content.Stamp(ctx, &rec)
	if _, ok := s.model.Collections[rec.Type]; !ok {
		return content.ErrUnknownType
	}
	for attempt := 0; attempt < maxAttempts; attempt++ {
		old, err := s.Get(ctx, rec.Type, rec.ID)
		if err != nil {
			return err
		}
		seq, err := s.nextSeq(ctx, rec.Type, rec.ID)
		if err != nil {
			return err
		}
		it, err := s.item(rec)
		if err != nil {
			return err
		}
		rev, err := revisionItem(ctx, rec, seq, content.Publishes(old, rec))
		if err != nil {
			return err
		}
		table := str(s.table(rec.Type))
		txItems := []types.TransactWriteItem{
			{Put: &types.Put{
				TableName:                 table,
				Item:                      it,
				ConditionExpression:       str("attribute_exists(id) AND published = :was"),
				ExpressionAttributeValues: map[string]types.AttributeValue{":was": boolAV(old.Published)},
			}},
			{Put: &types.Put{TableName: table, Item: rev, ConditionExpression: str("attribute_not_exists(id)")}},
		}
		putField := map[int]string{}
		if rec.Claims != nil {
			var prev map[string]string
			prev, err = s.recordClaims(ctx, rec.Type, rec.ID)
			if err != nil {
				return err
			}
			claimItems, claimPutField, claimErr := claimWrites(table, rec.Type, rec.ID, prev, rec.Claims)
			if claimErr != nil {
				return claimErr
			}
			offset := len(txItems)
			txItems = append(txItems, claimItems...)
			for i, field := range claimPutField {
				putField[offset+i] = field
			}
		}
		if rec.PublicSync != nil {
			txItems = append(txItems, jobPut(s.table(rec.Type), rec.PublicSync))
		}
		txItems = append(txItems, s.scheduleTxItems(old.Schedule, rec.Schedule, rec.Type, rec.ID)...)
		if len(txItems) > 100 {
			return fmt.Errorf("update record %s: too many items for one DynamoDB transaction (%d)", rec.ID, len(txItems))
		}
		_, err = s.api.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: txItems})
		if err != nil {
			at := failedIndex(err)
			if f, ok := putField[at]; ok {
				return &content.SlugClaimedError{Field: f}
			}
			if at >= 0 {
				continue
			}
			return fmt.Errorf("update record %s: %w", rec.ID, err)
		}
		return s.prune(ctx, rec.Type, rec.ID)
	}
	return fmt.Errorf("update record %s: too many concurrent writes", rec.ID)
}

// prune applies the retention bound to a record's revisions. It runs after the write that added a revision,
// so a failure here leaves one extra revision until the next write, never a lost one.
func (s *Store) prune(ctx context.Context, typ, id string) error {
	revs, err := s.revisionItems(ctx, typ, id)
	if err != nil {
		return err
	}
	published := make([]bool, len(revs))
	for i, it := range revs {
		published[i] = attrB(it, "publication")
	}
	for _, i := range content.PrunePlan(published) {
		if err := s.deleteItem(ctx, typ, revPartition, attrS(revs[i], "id")); err != nil {
			return err
		}
	}
	return nil
}

// Revisions returns the kept revisions of one record, oldest first.
func (s *Store) Revisions(ctx context.Context, typ, id string) ([]content.Revision, error) {
	if _, err := s.Get(ctx, typ, id); err != nil {
		return nil, err
	}
	items, err := s.revisionItems(ctx, typ, id)
	if err != nil {
		return nil, err
	}
	out := make([]content.Revision, 0, len(items))
	for _, it := range items {
		var data map[string]any
		if err := json.Unmarshal([]byte(attrS(it, "doc")), &data); err != nil {
			return nil, fmt.Errorf("decode revision of %s: %w", id, err)
		}
		seq, err := attrN(it, "seq")
		if err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, attrS(it, "at"))
		if err != nil {
			return nil, fmt.Errorf("parse revision time: %w", err)
		}
		var translations map[string]map[string]any
		if tr := attrS(it, "translations"); tr != "" {
			if err := json.Unmarshal([]byte(tr), &translations); err != nil {
				return nil, fmt.Errorf("decode translations of revision of %s: %w", id, err)
			}
		}
		var schedule *content.Schedule
		if rawSch := attrS(it, "schedule"); rawSch != "" {
			if schErr := json.Unmarshal([]byte(rawSch), &schedule); schErr != nil {
				return nil, fmt.Errorf("decode schedule of revision of %s: %w", id, schErr)
			}
		}
		out = append(out, content.Revision{
			Schedule:     schedule,
			Translations: translations,
			Seq:          seq, Published: attrB(it, "published"), Publication: attrB(it, "publication"),
			Data: data, CreatedAt: at, Author: attrS(it, "author"),
		})
	}
	return out, nil
}

// dropHistory removes a deleted record's revisions and its sequence counter.
func (s *Store) dropHistory(ctx context.Context, typ, id string) error {
	revs, err := s.revisionItems(ctx, typ, id)
	if err != nil {
		return err
	}
	for _, it := range revs {
		if err := s.deleteItem(ctx, typ, revPartition, attrS(it, "id")); err != nil {
			return err
		}
	}
	return s.deleteItem(ctx, typ, seqPartition, id)
}

// deleteItem removes one item by its partition and sort key; a missing item is not an error.
func (s *Store) deleteItem(ctx context.Context, typ, pk, sk string) error {
	_, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: str(s.table(typ)),
		Key:       map[string]types.AttributeValue{"pk": sval(pk), "id": sval(sk)},
	})
	if err != nil {
		return fmt.Errorf("delete %s item: %w", pk, err)
	}
	return nil
}
