package dynamostore

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/oidc"
)

// fakeAuthAPI is a minimal in-memory DynamoDB API covering PutItem, GetItem and DeleteItem
// (with ReturnValueAllOld) so auth-state tests run without LocalStack.
type fakeAuthAPI struct {
	API
	mu    sync.Mutex
	items map[string]map[string]types.AttributeValue
}

func newFakeAuthAPI() *fakeAuthAPI {
	return &fakeAuthAPI{items: map[string]map[string]types.AttributeValue{}}
}

func itemID(key map[string]types.AttributeValue) string {
	return attrS(key, "pk") + "\x00" + attrS(key, "sk")
}

func (f *fakeAuthAPI) PutItem(_ context.Context, in *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[itemID(in.Item)] = maps.Clone(in.Item)
	return &dynamodb.PutItemOutput{}, nil
}

func (f *fakeAuthAPI) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item := f.items[itemID(in.Key)]
	if item == nil {
		return &dynamodb.GetItemOutput{}, nil
	}
	return &dynamodb.GetItemOutput{Item: maps.Clone(item)}, nil
}

func (f *fakeAuthAPI) DeleteItem(_ context.Context, in *dynamodb.DeleteItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.DeleteItemOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := itemID(in.Key)
	old := f.items[id]
	delete(f.items, id)
	out := &dynamodb.DeleteItemOutput{}
	if in.ReturnValues == types.ReturnValueAllOld && old != nil {
		out.Attributes = maps.Clone(old)
	}
	return out, nil
}

func TestFlowStore_PutAndSingleUseTake(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	fs := NewFlowStore(NewIdentity(newFakeAuthAPI(), "umlt_identity"))

	want := oidc.Flow{Nonce: "n-1", Verifier: "v-1", Expires: now.Add(10 * time.Minute)}
	if err := fs.Put(ctx, "state-1", want); err != nil {
		t.Fatalf("Put error = %v", err)
	}
	got, err := fs.Take(ctx, now, "state-1")
	if err != nil {
		t.Fatalf("Take error = %v", err)
	}
	if got.Nonce != want.Nonce || got.Verifier != want.Verifier || !got.Expires.Equal(want.Expires) {
		t.Fatalf("Take = %+v, want %+v", got, want)
	}
	if _, err := fs.Take(ctx, now, "state-1"); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("second Take error = %v, want oidc.ErrInvalidState", err)
	}
}

func TestFlowStore_ExpiredFlowIsRefused(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	fs := NewFlowStore(NewIdentity(newFakeAuthAPI(), "umlt_identity"))

	if err := fs.Put(ctx, "state-exp", oidc.Flow{Nonce: "n", Verifier: "v", Expires: now.Add(time.Minute)}); err != nil {
		t.Fatalf("Put error = %v", err)
	}
	if _, err := fs.Take(ctx, now.Add(2*time.Minute), "state-exp"); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("expired Take error = %v, want oidc.ErrInvalidState", err)
	}
}

func TestRateLimitStore_BlocksExpiresAndClears(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	rl := NewRateLimitStore(NewIdentity(newFakeAuthAPI(), "umlt_identity"), 2, 15*time.Minute, clock)

	if _, blocked, err := rl.Blocked(ctx, "ip|1.2.3.4"); err != nil || blocked {
		t.Fatalf("initial Blocked = (%v, %v), want (false, nil)", blocked, err)
	}
	if err := rl.RecordFailure(ctx, "ip|1.2.3.4", "login|ann"); err != nil {
		t.Fatalf("first RecordFailure error = %v", err)
	}
	if _, blocked, err := rl.Blocked(ctx, "ip|1.2.3.4"); err != nil || blocked {
		t.Fatalf("after 1 failure Blocked = (%v, %v), want (false, nil)", blocked, err)
	}
	now = now.Add(time.Minute)
	if err := rl.RecordFailure(ctx, "ip|1.2.3.4", "login|ann"); err != nil {
		t.Fatalf("second RecordFailure error = %v", err)
	}
	retry, blocked, err := rl.Blocked(ctx, "ip|1.2.3.4", "login|ann")
	if err != nil || !blocked || retry <= 0 {
		t.Fatalf("after 2 failures Blocked = (%v, %v, %v), want blocked with retry > 0", retry, blocked, err)
	}
	if err := rl.Clear(ctx, "login|ann"); err != nil {
		t.Fatalf("Clear error = %v", err)
	}
	if _, blocked, err := rl.Blocked(ctx, "login|ann"); err != nil || blocked {
		t.Fatalf("after Clear Blocked(login) = (%v, %v), want (false, nil)", blocked, err)
	}
	if _, blocked, err := rl.Blocked(ctx, "ip|1.2.3.4"); err != nil || !blocked {
		t.Fatalf("after Clear(login) Blocked(ip) = (%v, %v), want (true, nil)", blocked, err)
	}
	now = now.Add(15 * time.Minute)
	if _, blocked, err := rl.Blocked(ctx, "ip|1.2.3.4"); err != nil || blocked {
		t.Fatalf("after window expiry Blocked = (%v, %v), want (false, nil)", blocked, err)
	}
}

// UpdateItem covers the two expressions RateLimitStore uses: append one hit, and replace the list.
func (f *fakeAuthAPI) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := itemID(in.Key)
	item := f.items[id]
	if item == nil {
		item = maps.Clone(in.Key)
		f.items[id] = item
	}
	if kept, ok := in.ExpressionAttributeValues[":kept"]; ok {
		item["hits"] = kept
	} else {
		hit := in.ExpressionAttributeValues[":hit"].(*types.AttributeValueMemberL)
		var old []types.AttributeValue
		if l, ok := item["hits"].(*types.AttributeValueMemberL); ok {
			old = l.Value
		}
		item["hits"] = &types.AttributeValueMemberL{Value: append(slices.Clone(old), hit.Value...)}
	}
	return &dynamodb.UpdateItemOutput{Attributes: maps.Clone(item)}, nil
}
