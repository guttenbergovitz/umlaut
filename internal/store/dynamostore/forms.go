package dynamostore

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/forms"
)

// Forms keeps submissions in the same table as accounts, one partition per form. The sort key
// starts with the time, so a list and a purge read by time without a scan (ADR 0052). It is also the
// submission's ID, and goes into panel addresses.
func (s *IdentityStore) Forms() forms.Store { return submissions{s} }

type submissions struct{ s *IdentityStore }

func formPartition(form string) string { return "submission#" + form }

// timeKey sorts like the time it stands for.
func timeKey(t time.Time) string { return fmt.Sprintf("%019d", t.UnixNano()) }

func (f submissions) Add(ctx context.Context, sub forms.Submission) (forms.Submission, error) {
	data, err := json.Marshal(sub.Data)
	if err != nil {
		return forms.Submission{}, fmt.Errorf("encode submission: %w", err)
	}
	sub.ID = timeKey(sub.CreatedAt) + "-" + rand.Text()
	_, err = f.s.api.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: str(f.s.table),
		Item: map[string]types.AttributeValue{
			"pk": sval(formPartition(sub.Form)), "sk": sval(sub.ID), "doc": sval(string(data)),
			"read": &types.AttributeValueMemberBOOL{Value: sub.Read},
		},
	})
	if err != nil {
		return forms.Submission{}, fmt.Errorf("store submission: %w", err)
	}
	return sub, nil
}

func (f submissions) List(ctx context.Context, form string) ([]forms.Submission, error) {
	items, err := f.s.queryPartition(ctx, formPartition(form), "", true, 0)
	if err != nil {
		return nil, err
	}
	var out []forms.Submission
	for _, it := range items {
		sub := forms.Submission{ID: attrS(it, "sk"), Form: form}
		var nanos int64
		if _, err := fmt.Sscanf(sub.ID, "%d-", &nanos); err != nil {
			return nil, fmt.Errorf("submission key %q: %w", sub.ID, err)
		}
		sub.CreatedAt = time.Unix(0, nanos).UTC()
		if err := json.Unmarshal([]byte(attrS(it, "doc")), &sub.Data); err != nil {
			return nil, fmt.Errorf("decode submission %s: %w", sub.ID, err)
		}
		if read, ok := it["read"].(*types.AttributeValueMemberBOOL); ok {
			sub.Read = read.Value
		}
		out = append(out, sub)
	}
	return out, nil
}

func (f submissions) Purge(ctx context.Context, form string, before time.Time) error {
	in := &dynamodb.QueryInput{
		TableName:              str(f.s.table),
		KeyConditionExpression: str("pk = :pk AND sk < :before"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk": sval(formPartition(form)), ":before": sval(timeKey(before)),
		},
		ProjectionExpression: str("pk, sk"),
	}
	for {
		page, err := f.s.api.Query(ctx, in)
		if err != nil {
			return fmt.Errorf("find old submissions: %w", err)
		}
		if err := f.s.deleteKeys(ctx, page.Items); err != nil {
			return err
		}
		if page.LastEvaluatedKey == nil {
			return nil
		}
		in.ExclusiveStartKey = page.LastEvaluatedKey
	}
}

func (f submissions) SetRead(ctx context.Context, form, id string, read bool) error {
	_, err := f.s.api.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                str(f.s.table),
		Key:                      keyOf(formPartition(form), id),
		UpdateExpression:         str("SET #read = :v"),
		ConditionExpression:      str("attribute_exists(sk)"),
		ExpressionAttributeNames: map[string]string{"#read": "read"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":v": &types.AttributeValueMemberBOOL{Value: read},
		},
	})
	return found(err)
}

func (f submissions) Delete(ctx context.Context, form, id string) error {
	_, err := f.s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:           str(f.s.table),
		Key:                 keyOf(formPartition(form), id),
		ConditionExpression: str("attribute_exists(sk)"),
	})
	return found(err)
}

// found turns a failed existence condition into forms.ErrNotFound.
func found(err error) error {
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) {
		return forms.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("change submission: %w", err)
	}
	return nil
}
