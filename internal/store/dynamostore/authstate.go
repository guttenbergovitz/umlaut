package dynamostore

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/oidc"
)

const (
	oidcFlowPartition  = "oidcflow"
	rateLimitPartition = "ratelimit"
)

// FlowStore stores pending OIDC sign-in flows inside the identity table (partition "oidcflow").
// Each item carries a numeric "ttl" attribute (Unix seconds) so DynamoDB TTL can expire abandoned
// sign-ins automatically. Take deletes and returns the item atomically for single-use enforcement
// across concurrent Lambda instances (ADR 0047, ADR 0051).
type FlowStore struct {
	store *IdentityStore
}

var _ oidc.FlowStore = (*FlowStore)(nil)

// NewFlowStore returns an oidc.FlowStore backed by the DynamoDB identity table of store.
func NewFlowStore(store *IdentityStore) *FlowStore {
	return &FlowStore{store: store}
}

// Put writes a pending OIDC sign-in flow keyed by state.
func (f *FlowStore) Put(ctx context.Context, state string, flow oidc.Flow) error {
	body, err := json.Marshal(flow)
	if err != nil {
		return fmt.Errorf("encode oidc flow: %w", err)
	}
	item := map[string]types.AttributeValue{
		"pk":  sval(oidcFlowPartition),
		"sk":  sval(state),
		"doc": sval(string(body)),
	}
	if !flow.Expires.IsZero() {
		item["ttl"] = &types.AttributeValueMemberN{Value: strconv.FormatInt(flow.Expires.Unix(), 10)}
	}
	_, err = f.store.api.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: str(f.store.table),
		Item:      item,
	})
	if err != nil {
		return fmt.Errorf("put oidc flow: %w", err)
	}
	return nil
}

// Take atomically deletes and returns the flow for state. Missing or expired flows return
// oidc.ErrInvalidState.
func (f *FlowStore) Take(ctx context.Context, now time.Time, state string) (oidc.Flow, error) {
	out, err := f.store.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:    str(f.store.table),
		Key:          keyOf(oidcFlowPartition, state),
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return oidc.Flow{}, fmt.Errorf("take oidc flow: %w", err)
	}
	if len(out.Attributes) == 0 {
		return oidc.Flow{}, oidc.ErrInvalidState
	}
	var flow oidc.Flow
	if err := json.Unmarshal([]byte(attrS(out.Attributes, "doc")), &flow); err != nil {
		return oidc.Flow{}, fmt.Errorf("decode oidc flow: %w", err)
	}
	if now.After(flow.Expires) {
		return oidc.Flow{}, oidc.ErrInvalidState
	}
	return flow, nil
}

// RateLimitStore stores sliding-window failure timestamps inside the identity table (partition
// "ratelimit") so sign-in and bearer limits are shared across Lambda instances (ADR 0012, ADR 0051).
// Each item carries a numeric "ttl" attribute (Unix seconds) for automatic DynamoDB expiration.
type RateLimitStore struct {
	store  *IdentityStore
	max    int
	window time.Duration
	now    func() time.Time
}

var _ identity.RateLimitStore = (*RateLimitStore)(nil)

// NewRateLimitStore returns an identity.RateLimitStore backed by the DynamoDB identity table of store.
func NewRateLimitStore(store *IdentityStore, maxFailures int, window time.Duration, now func() time.Time) *RateLimitStore {
	if now == nil {
		now = time.Now
	}
	return &RateLimitStore{store: store, max: maxFailures, window: window, now: now}
}

// Blocked reports whether any key has reached max failures inside the sliding window, and how long
// until the oldest blocking failure expires.
func (r *RateLimitStore) Blocked(ctx context.Context, keys ...string) (time.Duration, bool, error) {
	now := r.now()
	var retry time.Duration
	for _, k := range keys {
		entries, err := r.loadPruned(ctx, k, now)
		if err != nil {
			return 0, false, err
		}
		if len(entries) < r.max {
			continue
		}
		oldest := time.Unix(0, entries[0])
		if wait := r.window - now.Sub(oldest); wait > retry {
			retry = wait
		}
	}
	if retry <= 0 {
		return 0, false, nil
	}
	return retry, true, nil
}

// RecordFailure appends the current timestamp to each key's sliding window.
func (r *RateLimitStore) RecordFailure(ctx context.Context, keys ...string) error {
	now := r.now()
	ttl := now.Add(r.window).Unix()
	for _, k := range keys {
		entries, err := r.loadPruned(ctx, k, now)
		if err != nil {
			return err
		}
		entries = append(entries, now.UnixNano())
		body, err := json.Marshal(entries)
		if err != nil {
			return fmt.Errorf("encode rate limit %s: %w", k, err)
		}
		_, err = r.store.api.PutItem(ctx, &dynamodb.PutItemInput{
			TableName: str(r.store.table),
			Item: map[string]types.AttributeValue{
				"pk":  sval(rateLimitPartition),
				"sk":  sval(k),
				"doc": sval(string(body)),
				"ttl": &types.AttributeValueMemberN{Value: strconv.FormatInt(ttl, 10)},
			},
		})
		if err != nil {
			return fmt.Errorf("put rate limit %s: %w", k, err)
		}
	}
	return nil
}

// Clear removes the failure bucket for one key.
func (r *RateLimitStore) Clear(ctx context.Context, key string) error {
	_, err := r.store.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: str(r.store.table),
		Key:       keyOf(rateLimitPartition, key),
	})
	if err != nil {
		return fmt.Errorf("clear rate limit %s: %w", key, err)
	}
	return nil
}

func (r *RateLimitStore) loadPruned(ctx context.Context, key string, now time.Time) ([]int64, error) {
	consistent := true
	res, err := r.store.api.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      str(r.store.table),
		Key:            keyOf(rateLimitPartition, key),
		ConsistentRead: &consistent,
	})
	if err != nil {
		return nil, fmt.Errorf("get rate limit %s: %w", key, err)
	}
	if len(res.Item) == 0 {
		return nil, nil
	}
	var raw []int64
	if err := json.Unmarshal([]byte(attrS(res.Item, "doc")), &raw); err != nil {
		return nil, fmt.Errorf("decode rate limit %s: %w", key, err)
	}
	kept := raw[:0]
	for _, ns := range raw {
		if now.Sub(time.Unix(0, ns)) < r.window {
			kept = append(kept, ns)
		}
	}
	return kept, nil
}
