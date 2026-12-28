package dynamostore

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

const syncJobPartition = "syncjob"

var _ content.PublicSyncRepository = (*Store)(nil)

func jobItem(job content.PublicSyncJob) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{
		"pk":      sval(syncJobPartition),
		"id":      sval(job.Type + "\x1f" + job.ID),
		"typ":     sval(job.Type),
		"rid":     sval(job.ID),
		"version": &types.AttributeValueMemberN{Value: strconv.FormatInt(job.Version, 10)},
		"remove":  boolAV(job.Remove),
	}
}

func jobPut(table string, job *content.PublicSyncJob) types.TransactWriteItem {
	return types.TransactWriteItem{Put: &types.Put{
		TableName:           str(table),
		Item:                jobItem(*job),
		ConditionExpression: str("attribute_not_exists(id) OR version <= :v"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":v": &types.AttributeValueMemberN{Value: strconv.FormatInt(job.Version, 10)},
		},
	}}
}

func isConditionalFailed(err error) bool {
	var failed *types.ConditionalCheckFailedException
	return errors.As(err, &failed)
}

func decodeJob(it map[string]types.AttributeValue) (content.PublicSyncJob, error) {
	v, ok := it["version"].(*types.AttributeValueMemberN)
	if !ok {
		return content.PublicSyncJob{}, errors.New("sync job without numeric version")
	}
	ver, err := strconv.ParseInt(v.Value, 10, 64)
	if err != nil {
		return content.PublicSyncJob{}, err
	}
	return content.PublicSyncJob{
		Type:    attrS(it, "typ"),
		ID:      attrS(it, "rid"),
		Version: ver,
		Remove:  attrB(it, "remove"),
	}, nil
}

// PendingPublicSync implements content.PublicSyncRepository. It queries the syncjob partition of each
// collection table rather than scanning records.
func (s *Store) PendingPublicSync(ctx context.Context, limit int) ([]content.PublicSyncJob, error) {
	if limit <= 0 {
		limit = 100
	}
	var out []content.PublicSyncJob
	for _, typ := range slices.Sorted(maps.Keys(s.model.Collections)) {
		if len(out) >= limit {
			break
		}
		in := &dynamodb.QueryInput{
			TableName:                 str(s.table(typ)),
			KeyConditionExpression:    str("pk = :pk"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":pk": sval(syncJobPartition)},
			Limit:                     aws.Int32(int32(limit - len(out))),
		}
		for {
			page, err := s.api.Query(ctx, in)
			if err != nil {
				return nil, fmt.Errorf("query sync jobs of %s: %w", typ, err)
			}
			for _, it := range page.Items {
				j, err := decodeJob(it)
				if err != nil {
					return nil, err
				}
				out = append(out, j)
			}
			if len(page.LastEvaluatedKey) == 0 || len(out) >= limit {
				break
			}
			in.ExclusiveStartKey = page.LastEvaluatedKey
		}
	}
	slices.SortFunc(out, func(a, b content.PublicSyncJob) int {
		if a.Type != b.Type {
			return strings.Compare(a.Type, b.Type)
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ClearPublicSync implements content.PublicSyncRepository using a version guard per item.
func (s *Store) ClearPublicSync(ctx context.Context, jobs []content.PublicSyncJob) error {
	for _, j := range jobs {
		_, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
			TableName:                 str(s.table(j.Type)),
			Key:                       map[string]types.AttributeValue{"pk": sval(syncJobPartition), "id": sval(j.Type + "\x1f" + j.ID)},
			ConditionExpression:       str("version <= :v"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":v": &types.AttributeValueMemberN{Value: strconv.FormatInt(j.Version, 10)}},
		})
		if err != nil && !isConditionalFailed(err) {
			return fmt.Errorf("clear sync job %s/%s: %w", j.Type, j.ID, err)
		}
	}
	return nil
}

// PutPublicSync implements content.PublicSyncRepository.
func (s *Store) PutPublicSync(ctx context.Context, job content.PublicSyncJob) error {
	_, err := s.api.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:                 str(s.table(job.Type)),
		Item:                      jobItem(job),
		ConditionExpression:       str("attribute_not_exists(id) OR version <= :v"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":v": &types.AttributeValueMemberN{Value: strconv.FormatInt(job.Version, 10)}},
	})
	if err != nil && !isConditionalFailed(err) {
		return fmt.Errorf("put sync job %s/%s: %w", job.Type, job.ID, err)
	}
	return nil
}
