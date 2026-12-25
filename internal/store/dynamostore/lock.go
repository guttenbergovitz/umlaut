package dynamostore

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const lockPartition = "lock"

// WriteLock is the content write lock shared by every instance (ADR 0054): one leased item in the
// identity table.
//
// ponytail: one global lock, enough for editorial traffic; lock per type if writes queue up. The
// lease is not renewed, so a write must finish within it: keep the Lambda timeout below Lease.
type WriteLock struct {
	store *IdentityStore
	// Lease is how long a holder keeps the lock if it never releases it.
	Lease time.Duration
	// Wait is how long Lock waits for another holder before it gives up with content.ErrBusy.
	Wait time.Duration
}

var _ content.Locker = (*WriteLock)(nil)

// NewWriteLock returns the write lock kept in the identity table of store.
func NewWriteLock(store *IdentityStore) *WriteLock {
	return &WriteLock{store: store, Lease: time.Minute, Wait: 10 * time.Second}
}

// Lock takes the lease, or takes it over once the last one has run out.
func (l *WriteLock) Lock(ctx context.Context) (func(), error) {
	owner := rand.Text()
	deadline := time.Now().Add(l.Wait)
	for {
		now := time.Now()
		_, err := l.store.api.PutItem(ctx, &dynamodb.PutItemInput{
			TableName: str(l.store.table),
			Item: map[string]types.AttributeValue{
				"pk":      sval(lockPartition),
				"sk":      sval("content"),
				"holder":  sval(owner),
				"expires": &types.AttributeValueMemberN{Value: strconv.FormatInt(now.Add(l.Lease).UnixMilli(), 10)},
			},
			ConditionExpression: str("attribute_not_exists(pk) OR expires < :now"),
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":now": &types.AttributeValueMemberN{Value: strconv.FormatInt(now.UnixMilli(), 10)},
			},
		})
		if err == nil {
			break
		}
		var held *types.ConditionalCheckFailedException
		if !errors.As(err, &held) {
			return nil, fmt.Errorf("take write lock: %w", err)
		}
		if now.After(deadline) {
			return nil, content.ErrBusy
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return func() {
		// A cancelled request still releases. A failed release ends with the lease.
		_, _ = l.store.api.DeleteItem(context.WithoutCancel(ctx), &dynamodb.DeleteItemInput{
			TableName:                 str(l.store.table),
			Key:                       keyOf(lockPartition, "content"),
			ConditionExpression:       str("holder = :me"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":me": sval(owner)},
		})
	}, nil
}
