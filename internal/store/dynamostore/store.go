// Package dynamostore is a spike of the access-pattern design (ADR 0052) on DynamoDB. It stores content
// records, one table per collection. The table is keyed by a constant partition "r" and the record ID, so
// the implicit pattern all is one query on the table. Each declared pattern is a global secondary index
// whose partition key is the encoded equality values and whose sort key is the encoded sort value and the
// ID; a pattern read is one query with a key condition, so the page is an exclusive start on that sort key.
package dynamostore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/content"
	contentschema "github.com/guttenbergovitz/umlaut/internal/schema"
)

// errNoIndex is returned for a read no declared pattern can serve. The service refuses such reads first,
// so reaching it means the model and the table disagree.
var errNoIndex = errors.New("dynamostore: no index serves this read")

// partition is the constant partition key of the base table.
const partition = "r"

// anyKey is the partition value of a pattern with no equality fields. DynamoDB refuses an empty key value.
const anyKey = "*"

// equalKey joins the encoded equality values of a pattern into its index partition key.
func equalKey(values []string) string {
	if len(values) == 0 {
		return anyKey
	}
	return strings.Join(values, "\x1f")
}

// API is the part of the DynamoDB client the store uses. *dynamodb.Client satisfies it.
type API interface {
	PutItem(ctx context.Context, in *dynamodb.PutItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	DeleteItem(ctx context.Context, in *dynamodb.DeleteItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.DeleteItemOutput, error)
	Query(ctx context.Context, in *dynamodb.QueryInput, opts ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	CreateTable(ctx context.Context, in *dynamodb.CreateTableInput, opts ...func(*dynamodb.Options)) (*dynamodb.CreateTableOutput, error)
	DescribeTable(ctx context.Context, in *dynamodb.DescribeTableInput, opts ...func(*dynamodb.Options)) (*dynamodb.DescribeTableOutput, error)
	DeleteTable(ctx context.Context, in *dynamodb.DeleteTableInput, opts ...func(*dynamodb.Options)) (*dynamodb.DeleteTableOutput, error)
	UpdateItem(ctx context.Context, in *dynamodb.UpdateItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
	TransactWriteItems(ctx context.Context, in *dynamodb.TransactWriteItemsInput, opts ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

// Store is a content.Repository for records on DynamoDB, with the pattern reads of content.PatternRepository.
type Store struct {
	api    API
	prefix string
	model  *contentschema.Model
}

var _ content.PatternRepository = (*Store)(nil)

// New returns a store for the model's collections. Tables are named prefix + "_" + collection.
func New(api API, prefix string, model *contentschema.Model) *Store {
	return &Store{api: api, prefix: prefix, model: model}
}

func (s *Store) table(typ string) string {
	return s.prefix + "_" + typ
}

// indexName is the name of the index that serves a declared pattern.
func indexName(pattern string) string {
	return "pat_" + pattern
}

// EnsureTables creates the table and the index of every declared pattern, and waits until they are active.
// It is idempotent. The tables use on-demand billing, so cost follows the reads and writes.
func (s *Store) EnsureTables(ctx context.Context) error {
	for _, typ := range slices.Sorted(maps.Keys(s.model.Collections)) {
		coll := s.model.Collections[typ]
		attrs := []types.AttributeDefinition{
			{AttributeName: str("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: str("id"), AttributeType: types.ScalarAttributeTypeS},
		}
		var gsis []types.GlobalSecondaryIndex
		for _, p := range coll.AccessPatterns {
			gk, gs := "gk_"+p.Name, "gs_"+p.Name
			attrs = append(attrs,
				types.AttributeDefinition{AttributeName: str(gk), AttributeType: types.ScalarAttributeTypeS},
				types.AttributeDefinition{AttributeName: str(gs), AttributeType: types.ScalarAttributeTypeS})
			gsis = append(gsis, types.GlobalSecondaryIndex{
				IndexName: str(indexName(p.Name)),
				KeySchema: []types.KeySchemaElement{
					{AttributeName: str(gk), KeyType: types.KeyTypeHash},
					{AttributeName: str(gs), KeyType: types.KeyTypeRange},
				},
				Projection: &types.Projection{ProjectionType: types.ProjectionTypeAll},
			})
		}
		_, err := s.api.CreateTable(ctx, &dynamodb.CreateTableInput{
			TableName:            str(s.table(typ)),
			BillingMode:          types.BillingModePayPerRequest,
			AttributeDefinitions: attrs,
			KeySchema: []types.KeySchemaElement{
				{AttributeName: str("pk"), KeyType: types.KeyTypeHash},
				{AttributeName: str("id"), KeyType: types.KeyTypeRange},
			},
			GlobalSecondaryIndexes: gsis,
		})
		var inUse *types.ResourceInUseException
		if err != nil && !errors.As(err, &inUse) {
			return fmt.Errorf("create table %s: %w", s.table(typ), err)
		}
		if err := s.waitActive(ctx, typ); err != nil {
			return err
		}
	}
	if err := s.ensureScheduleTable(ctx); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureScheduleTable(ctx context.Context) error {
	_, err := s.api.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:   str(s.scheduleTable()),
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: str("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: str("id"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: str("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: str("id"), KeyType: types.KeyTypeRange},
		},
	})
	var inUse *types.ResourceInUseException
	if err != nil && !errors.As(err, &inUse) {
		return fmt.Errorf("create table %s: %w", s.scheduleTable(), err)
	}
	return waitTable(ctx, s.api, s.scheduleTable())
}

// DeleteTables removes the tables of the model. Tests use it to clean up.
func (s *Store) DeleteTables(ctx context.Context) error {
	for _, typ := range slices.Sorted(maps.Keys(s.model.Collections)) {
		if _, err := s.api.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: str(s.table(typ))}); err != nil {
			var missing *types.ResourceNotFoundException
			if !errors.As(err, &missing) {
				return fmt.Errorf("delete table %s: %w", s.table(typ), err)
			}
		}
	}
	if _, err := s.api.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: str(s.scheduleTable())}); err != nil {
		var missing *types.ResourceNotFoundException
		if !errors.As(err, &missing) {
			return fmt.Errorf("delete table %s: %w", s.scheduleTable(), err)
		}
	}
	return nil
}

// waitActive polls until the table and its indexes are active.
func (s *Store) waitActive(ctx context.Context, typ string) error {
	return waitTable(ctx, s.api, s.table(typ))
}

// waitTable polls until a table and its indexes are active.
func waitTable(ctx context.Context, api API, name string) error {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		out, err := api.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: str(name)})
		if err != nil {
			return fmt.Errorf("describe table %s: %w", name, err)
		}
		ready := out.Table.TableStatus == types.TableStatusActive
		for _, g := range out.Table.GlobalSecondaryIndexes {
			ready = ready && g.IndexStatus == types.IndexStatusActive
		}
		if ready {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("table %s is not active", name)
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// item is the stored form of a record: its draft and live data as JSON, its state, and the index keys
// of every declared pattern of its type.
func (s *Store) item(rec content.Record) (map[string]types.AttributeValue, error) {
	data, err := json.Marshal(rec.Data)
	if err != nil {
		return nil, fmt.Errorf("encode record %s: %w", rec.ID, err)
	}
	out := map[string]types.AttributeValue{
		"pk":        &types.AttributeValueMemberS{Value: partition},
		"id":        &types.AttributeValueMemberS{Value: rec.ID},
		"published": &types.AttributeValueMemberBOOL{Value: rec.Published},
		"data":      &types.AttributeValueMemberS{Value: string(data)},
	}
	if rec.CreatedBy != "" {
		out["created_by"] = &types.AttributeValueMemberS{Value: rec.CreatedBy}
	}
	if rec.FirstPublishedAt != nil {
		out["first_published_at"] = sval(rec.FirstPublishedAt.UTC().Format(time.RFC3339Nano))
	}
	if rec.LastPublishedAt != nil {
		out["last_published_at"] = sval(rec.LastPublishedAt.UTC().Format(time.RFC3339Nano))
	}
	if rec.UpdatedAt != nil {
		out["updated_at"] = sval(rec.UpdatedAt.UTC().Format(time.RFC3339Nano))
	}
	if rec.UpdatedBy != "" {
		out["updated_by"] = sval(rec.UpdatedBy)
	}
	if rec.Review != nil {
		if body, err := json.Marshal(rec.Review); err == nil {
			out["review"] = sval(string(body))
		}
	}
	if rec.DeletedAt != nil {
		out["deleted_at"] = sval(rec.DeletedAt.UTC().Format(time.RFC3339Nano))
	}
	if len(rec.Translations) > 0 {
		tr, err := json.Marshal(rec.Translations)
		if err != nil {
			return nil, fmt.Errorf("encode translations of %s: %w", rec.ID, err)
		}
		out["translations"] = sval(string(tr))
	}
	if len(rec.LiveTranslations) > 0 {
		tr, err := json.Marshal(rec.LiveTranslations)
		if err != nil {
			return nil, fmt.Errorf("encode live translations of %s: %w", rec.ID, err)
		}
		out["live_translations"] = sval(string(tr))
	}
	if rec.Live != nil {
		live, err := json.Marshal(rec.Live)
		if err != nil {
			return nil, fmt.Errorf("encode live version of %s: %w", rec.ID, err)
		}
		out["live"] = &types.AttributeValueMemberS{Value: string(live)}
	}
	if rec.Schedule != nil {
		sch, schErr := json.Marshal(rec.Schedule)
		if schErr != nil {
			return nil, fmt.Errorf("encode schedule of %s: %w", rec.ID, schErr)
		}
		out["schedule"] = sval(string(sch))
		out["schedule_version"] = &types.AttributeValueMemberN{Value: strconv.FormatInt(rec.Schedule.Version, 10)}
	}
	coll := s.model.Collections[rec.Type]
	for _, p := range coll.AccessPatterns {
		eq := make([]string, 0, len(p.Equal))
		for _, f := range p.Equal {
			eq = append(eq, encode(rec.Data[f]))
		}
		sortField := p.Sort
		if sortField == "" {
			sortField = "id"
		}
		var value any = rec.ID
		if sortField != "id" {
			value = rec.Data[sortField]
		}
		out["gk_"+p.Name] = &types.AttributeValueMemberS{Value: equalKey(eq)}
		out["gs_"+p.Name] = &types.AttributeValueMemberS{Value: position(value, rec.ID)}
	}
	return out, nil
}

// position is the sort key of a record: its ordered value, then its ID. The ID breaks ties, as in the service.
func position(value any, id string) string {
	return encode(value) + "#" + id
}

// Insert stores a new record under a fresh ID and returns it.

// Update replaces an existing record. It returns content.ErrNotFound for an unknown ID.

// Get returns one record, or content.ErrNotFound.
func (s *Store) Get(ctx context.Context, typ, id string) (content.Record, error) {
	if _, ok := s.model.Collections[typ]; !ok {
		return content.Record{}, content.ErrUnknownType
	}
	out, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: str(s.table(typ)),
		Key:       map[string]types.AttributeValue{"pk": sval(partition), "id": sval(id)},
	})
	if err != nil {
		return content.Record{}, fmt.Errorf("get record %s: %w", id, err)
	}
	if out.Item == nil {
		return content.Record{}, content.ErrNotFound
	}
	return decode(out.Item, typ)
}

// Delete removes a record and releases its slug claims. It returns content.ErrNotFound for an unknown ID.
func (s *Store) Delete(ctx context.Context, typ, id string) error {
	oldRec, getErr := s.Get(ctx, typ, id)
	if getErr != nil {
		return getErr
	}
	claims, err := s.recordClaims(ctx, typ, id)
	if err != nil {
		return err
	}
	for field, value := range claims {
		if rerr := s.releaseClaim(ctx, typ, id, field, value); rerr != nil {
			return rerr
		}
	}
	_, err = s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:           str(s.table(typ)),
		Key:                 map[string]types.AttributeValue{"pk": sval(partition), "id": sval(id)},
		ConditionExpression: str("attribute_exists(id)"),
	})
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) {
		return content.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete record %s: %w", id, err)
	}
	_, err = s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: str(s.table(typ)),
		Key:       map[string]types.AttributeValue{"pk": sval("claims"), "id": sval(recordClaimsKey(typ, id))},
	})
	if err != nil {
		return fmt.Errorf("delete claims of %s: %w", id, err)
	}
	if due, ok := oldRec.Schedule.EarliestDue(); ok {
		if _, derr := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
			TableName: str(s.scheduleTable()),
			Key:       map[string]types.AttributeValue{"pk": sval(schedulePartition), "id": sval(scheduleSK(due, typ, id))},
		}); derr != nil {
			return fmt.Errorf("delete schedule index of %s: %w", id, derr)
		}
	}
	return s.dropHistory(ctx, typ, id)
}

// List returns every record of a type in ID order: the implicit pattern all.
func (s *Store) List(ctx context.Context, typ string) ([]content.Record, error) {
	return s.ListMatching(ctx, typ, content.Match{SortField: "id", Limit: int(^uint(0) >> 1)})
}

// ListMatching answers a pattern read: the rows of one index, kept by the filters, in the order the match
// asks for, strictly after its position, at most Limit of them. A read that no declared index serves is
// refused with errNoIndex.
func (s *Store) ListMatching(ctx context.Context, typ string, m content.Match) ([]content.Record, error) {
	if _, ok := s.model.Collections[typ]; !ok {
		return nil, content.ErrUnknownType
	}
	in := &dynamodb.QueryInput{
		TableName:        str(s.table(typ)),
		ScanIndexForward: boolPtr(!m.Desc),
	}
	op := ">"
	if m.Desc {
		op = "<"
	}
	names := map[string]string{}
	values := map[string]types.AttributeValue{}
	if len(m.Equal) == 0 && (m.SortField == "" || m.SortField == "id") {
		// The implicit pattern: the base table, ordered by ID.
		in.KeyConditionExpression = str("pk = :pk")
		values[":pk"] = sval(partition)
		if m.After != nil {
			in.KeyConditionExpression = str("pk = :pk AND id " + op + " :after")
			values[":after"] = sval(m.After.ID)
		}
	} else {
		idx, err := s.indexFor(typ, m)
		if err != nil {
			return nil, err
		}
		in.IndexName = str(indexName(idx))
		gk, gs := "gk_"+idx, "gs_"+idx
		eq := make([]string, 0, len(m.Equal))
		for _, f := range s.patternEqual(typ, idx) {
			eq = append(eq, encode(m.Equal[f]))
		}
		values[":gk"] = sval(equalKey(eq))
		in.KeyConditionExpression = str(gk + " = :gk")
		if m.After != nil {
			in.KeyConditionExpression = str(gk + " = :gk AND " + gs + " " + op + " :after")
			values[":after"] = sval(position(content.OrderValue(*m.After, m.SortField), m.After.ID))
		}
	}
	var filters []string
	if m.PublicOnly {
		names["#published"] = "published"
		values[":yes"] = &types.AttributeValueMemberBOOL{Value: true}
		filters = append(filters, "#published = :yes")
	}
	if m.SkipDeleted {
		filters = append(filters, "attribute_not_exists(deleted_at)")
	}
	if m.OwnedBy != "" {
		names["#owner"] = "created_by"
		values[":owner"] = sval(m.OwnedBy)
		filters = append(filters, "#owner = :owner")
	}
	if len(filters) > 0 {
		in.FilterExpression = str(strings.Join(filters, " AND "))
	}
	if len(names) > 0 {
		in.ExpressionAttributeNames = names
	}
	in.ExpressionAttributeValues = values
	return s.collect(ctx, in, typ, m.Limit)
}

// collect runs the query page by page until it has limit records or the index is exhausted. A filter can
// empty a page, so the loop keeps reading.
func (s *Store) collect(ctx context.Context, in *dynamodb.QueryInput, typ string, limit int) ([]content.Record, error) {
	var out []content.Record
	for {
		page, err := s.api.Query(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("query %s: %w", typ, err)
		}
		for _, it := range page.Items {
			rec, err := decode(it, typ)
			if err != nil {
				return nil, err
			}
			out = append(out, rec)
			if len(out) == limit {
				return out, nil
			}
		}
		if page.LastEvaluatedKey == nil {
			return out, nil
		}
		in.ExclusiveStartKey = page.LastEvaluatedKey
	}
}

// indexFor finds the declared pattern whose equality fields and sort field the match uses.
func (s *Store) indexFor(typ string, m content.Match) (string, error) {
	want := m.SortField
	if want == "" {
		want = "id"
	}
	for _, p := range s.model.Collections[typ].AccessPatterns {
		sortField := p.Sort
		if sortField == "" {
			sortField = "id"
		}
		if sortField != want {
			continue
		}
		if len(p.Equal) != len(m.Equal) {
			continue
		}
		all := true
		for _, f := range p.Equal {
			if _, ok := m.Equal[f]; !ok {
				all = false
			}
		}
		if all {
			return p.Name, nil
		}
	}
	return "", errNoIndex
}

// patternEqual returns the equality fields of a declared pattern, in the order its key is built.
func (s *Store) patternEqual(typ, pattern string) []string {
	for _, p := range s.model.Collections[typ].AccessPatterns {
		if p.Name == pattern {
			return p.Equal
		}
	}
	return nil
}

// Singletons and revisions are not in the spike.

// claimKey is the key of one slug claim: a value of one field of one type, held by one record.
func claimKey(typ, field, value string) string {
	return typ + "\x1f" + field + "\x1f" + value
}

// recordClaimsKey is the key of the item that lists the claims a record holds, so a record write does not
// drop them.
func recordClaimsKey(typ, id string) string {
	return typ + "\x1f" + id
}

// SetSlugClaims replaces the claims of one record in one DynamoDB transaction: claim items that
// change, their releases and the summary item either all commit or none do. A claim another record
// holds returns a SlugClaimedError without changing anything.
func (s *Store) SetSlugClaims(ctx context.Context, typ, id string, claims map[string]string) error {
	prev, err := s.recordClaims(ctx, typ, id)
	if err != nil {
		return err
	}
	items, putField, err := claimWrites(str(s.table(typ)), typ, id, prev, claims)
	if err != nil {
		return err
	}
	if _, err := s.api.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: items}); err != nil {
		if f, ok := putField[failedIndex(err)]; ok {
			return &content.SlugClaimedError{Field: f}
		}
		return fmt.Errorf("set slug claims of %s: %w", id, err)
	}
	return nil
}

// claimWrites builds the claim item puts/deletes and summary write for moving a record's claims from
// prev to next. Item keys within one operation set are distinct, as TransactWriteItems requires.
// putField maps transaction indices of new/changed claim puts to their field name.
func claimWrites(table *string, typ, id string, prev, next map[string]string) ([]types.TransactWriteItem, map[int]string, error) {
	if len(prev)+len(next) > 100 {
		return nil, nil, fmt.Errorf("too many slug claims for one DynamoDB transaction")
	}
	var items []types.TransactWriteItem
	putField := map[int]string{}
	for _, field := range slices.Sorted(maps.Keys(prev)) {
		value := prev[field]
		if next[field] == value {
			continue
		}
		items = append(items, types.TransactWriteItem{Delete: &types.Delete{
			TableName:                 table,
			Key:                       map[string]types.AttributeValue{"pk": sval("claim"), "id": sval(claimKey(typ, field, value))},
			ConditionExpression:       str("rid = :me"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":me": sval(id)},
		}})
	}
	for _, field := range slices.Sorted(maps.Keys(next)) {
		value := next[field]
		if prev[field] == value {
			continue
		}
		putField[len(items)] = field
		items = append(items, types.TransactWriteItem{Put: &types.Put{
			TableName: table,
			Item: map[string]types.AttributeValue{
				"pk":  sval("claim"),
				"id":  sval(claimKey(typ, field, value)),
				"rid": sval(id),
			},
			ConditionExpression:       str("attribute_not_exists(id) OR rid = :me"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":me": sval(id)},
		}})
	}
	summary, err := summaryWrite(table, typ, id, next)
	if err != nil {
		return nil, nil, err
	}
	items = append(items, summary)
	return items, putField, nil
}

func summaryWrite(table *string, typ, id string, claims map[string]string) (types.TransactWriteItem, error) {
	key := map[string]types.AttributeValue{"pk": sval("claims"), "id": sval(recordClaimsKey(typ, id))}
	if len(claims) == 0 {
		return types.TransactWriteItem{Delete: &types.Delete{TableName: table, Key: key}}, nil
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return types.TransactWriteItem{}, fmt.Errorf("encode claims of %s: %w", id, err)
	}
	return types.TransactWriteItem{Put: &types.Put{
		TableName: table,
		Item: map[string]types.AttributeValue{
			"pk": key["pk"], "id": key["id"], "claims": sval(string(body)),
		},
	}}, nil
}

// releaseClaim deletes one claim, if this record still holds it.
func (s *Store) releaseClaim(ctx context.Context, typ, id, field, value string) error {
	_, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:                 str(s.table(typ)),
		Key:                       map[string]types.AttributeValue{"pk": sval("claim"), "id": sval(claimKey(typ, field, value))},
		ConditionExpression:       str("rid = :me"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":me": sval(id)},
	})
	var failed *types.ConditionalCheckFailedException
	if err != nil && !errors.As(err, &failed) {
		return fmt.Errorf("release claim %s: %w", field, err)
	}
	return nil
}

// recordClaims reads the claims a record holds, from the record's claims item.
func (s *Store) recordClaims(ctx context.Context, typ, id string) (map[string]string, error) {
	out, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: str(s.table(typ)),
		Key:       map[string]types.AttributeValue{"pk": sval("claims"), "id": sval(recordClaimsKey(typ, id))},
	})
	if err != nil {
		return nil, fmt.Errorf("read claims of %s: %w", id, err)
	}
	if out.Item == nil {
		return map[string]string{}, nil
	}
	var claims map[string]string
	if err := json.Unmarshal([]byte(attrS(out.Item, "claims")), &claims); err != nil {
		return nil, fmt.Errorf("decode claims of %s: %w", id, err)
	}
	return claims, nil
}

// decode reads a stored item back into a record.
func decode(it map[string]types.AttributeValue, typ string) (content.Record, error) {
	id := attrS(it, "id")
	var data map[string]any
	if err := json.Unmarshal([]byte(attrS(it, "data")), &data); err != nil {
		return content.Record{}, fmt.Errorf("decode record %s: %w", id, err)
	}
	rec := content.Record{
		ID:               id,
		Type:             typ,
		Data:             data,
		CreatedBy:        attrS(it, "created_by"),
		FirstPublishedAt: parseAttrTime(it, "first_published_at"),
		LastPublishedAt:  parseAttrTime(it, "last_published_at"),
		DeletedAt:        parseAttrTime(it, "deleted_at"),
		UpdatedAt:        parseAttrTime(it, "updated_at"),
		UpdatedBy:        attrS(it, "updated_by"),
	}
	if b, ok := it["published"].(*types.AttributeValueMemberBOOL); ok {
		rec.Published = b.Value
	}
	if review := attrS(it, "review"); review != "" {
		if err := json.Unmarshal([]byte(review), &rec.Review); err != nil {
			return content.Record{}, fmt.Errorf("decode review of %s: %w", id, err)
		}
	}
	if live := attrS(it, "live"); live != "" {
		if err := json.Unmarshal([]byte(live), &rec.Live); err != nil {
			return content.Record{}, fmt.Errorf("decode live version of %s: %w", id, err)
		}
	}
	if tr := attrS(it, "live_translations"); tr != "" {
		if err := json.Unmarshal([]byte(tr), &rec.LiveTranslations); err != nil {
			return content.Record{}, fmt.Errorf("decode live translations of %s: %w", id, err)
		}
	}
	if tr := attrS(it, "translations"); tr != "" {
		if err := json.Unmarshal([]byte(tr), &rec.Translations); err != nil {
			return content.Record{}, fmt.Errorf("decode translations of %s: %w", id, err)
		}
	}
	if sch := attrS(it, "schedule"); sch != "" {
		if err := json.Unmarshal([]byte(sch), &rec.Schedule); err != nil {
			return content.Record{}, fmt.Errorf("decode schedule of %s: %w", id, err)
		}
	}
	return rec, nil
}

func attrS(it map[string]types.AttributeValue, name string) string {
	if v, ok := it[name].(*types.AttributeValueMemberS); ok {
		return v.Value
	}
	return ""
}

func parseAttrTime(it map[string]types.AttributeValue, name string) *time.Time {
	raw := attrS(it, name)
	if raw == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func sval(s string) types.AttributeValue { return &types.AttributeValueMemberS{Value: s} }

func str(s string) *string { return &s }

func boolPtr(b bool) *bool { return &b }

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
