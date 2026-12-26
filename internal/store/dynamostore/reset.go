package dynamostore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// PutResetToken writes the token under its digest and remembers the digest under the user, so a
// newer request replaces the older token.
func (s *IdentityStore) PutResetToken(ctx context.Context, t identity.ResetToken) error {
	if err := s.DeleteResetTokens(ctx, t.UserID); err != nil {
		return err
	}
	doc, err := s.docWrite("reset", t.Hash, t, "")
	if err != nil {
		return err
	}
	return s.transact(ctx, doc, s.plainWrite("userreset", t.UserID, map[string]types.AttributeValue{"hash": sval(t.Hash)}))
}

// TakeResetToken deletes the token and reads what it deleted, so only one caller gets it.
func (s *IdentityStore) TakeResetToken(ctx context.Context, hash string, now time.Time) (identity.ResetToken, error) {
	res, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:           str(s.table),
		Key:                 keyOf("reset", hash),
		ConditionExpression: str("attribute_exists(sk)"),
		ReturnValues:        types.ReturnValueAllOld,
	})
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) {
		return identity.ResetToken{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.ResetToken{}, fmt.Errorf("take reset token: %w", err)
	}
	var t identity.ResetToken
	if err := json.Unmarshal([]byte(attrS(res.Attributes, "doc")), &t); err != nil {
		return identity.ResetToken{}, fmt.Errorf("decode reset token: %w", err)
	}
	if !t.ExpiresAt.After(now) {
		return identity.ResetToken{}, identity.ErrNotFound
	}
	return t, nil
}

func (s *IdentityStore) DeleteResetTokens(ctx context.Context, userID string) error {
	res, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{TableName: str(s.table), Key: keyOf("userreset", userID)})
	if err != nil {
		return fmt.Errorf("get reset token: %w", err)
	}
	if res.Item == nil {
		return nil
	}
	return s.deleteKeys(ctx, []map[string]types.AttributeValue{
		keyOf("reset", attrS(res.Item, "hash")),
		keyOf("userreset", userID),
	})
}
