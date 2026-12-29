package dynamostore

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// AppliedModel returns the content model baseline saved on DynamoDB (ADR 0071). It lives in the
// identity table under reserved keys pk="schema", sk="applied_model", never in a collection table.
func (s *Store) AppliedModel(ctx context.Context) ([]byte, bool, error) {
	out, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: str(s.prefix + "_identity"),
		Key:       map[string]types.AttributeValue{"pk": sval("schema"), "sk": sval("applied_model")},
	})
	if err != nil {
		var missing *types.ResourceNotFoundException
		if errors.As(err, &missing) {
			return nil, false, fmt.Errorf("identity table %s not found; run umlaut schema apply first: %w", s.prefix+"_identity", err)
		}
		return nil, false, fmt.Errorf("read applied model: %w", err)
	}
	if out.Item == nil {
		return nil, false, nil
	}
	body := attrS(out.Item, "body")
	return []byte(body), true, nil
}

// SaveAppliedModel records the applied model baseline in the identity table (ADR 0071).
func (s *Store) SaveAppliedModel(ctx context.Context, body []byte) error {
	_, err := s.api.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: str(s.prefix + "_identity"),
		Item: map[string]types.AttributeValue{
			"pk":   sval("schema"),
			"sk":   sval("applied_model"),
			"body": sval(string(body)),
		},
	})
	if err != nil {
		return fmt.Errorf("save applied model: %w", err)
	}
	return nil
}
