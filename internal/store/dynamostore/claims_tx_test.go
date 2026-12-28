package dynamostore

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

type cancelOnTxAPI struct {
	API
	cancel func()
}

func (f cancelOnTxAPI) TransactWriteItems(ctx context.Context, in *dynamodb.TransactWriteItemsInput, opts ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	f.cancel()
	return f.API.TransactWriteItems(ctx, in, opts...)
}

type failSummaryWriteAPI struct {
	API
	failTx bool
}

func (f failSummaryWriteAPI) PutItem(ctx context.Context, in *dynamodb.PutItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	if attrS(in.Item, "pk") == "claims" {
		return nil, errors.New("injected summary write failure")
	}
	return f.API.PutItem(ctx, in, opts...)
}

func (f failSummaryWriteAPI) TransactWriteItems(ctx context.Context, in *dynamodb.TransactWriteItemsInput, opts ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	if f.failTx {
		return nil, errors.New("injected transaction failure")
	}
	return f.API.TransactWriteItems(ctx, in, opts...)
}

func insertClaimed(t *testing.T, s *Store, slug string) content.Record {
	t.Helper()
	rec, err := s.Insert(context.Background(), content.Record{
		Type:   "articles",
		Data:   map[string]any{"slug": slug},
		Claims: map[string]string{"slug": slug},
	})
	if err != nil {
		t.Fatalf("insert %s: %v", slug, err)
	}
	return rec
}

func TestDynamo_UpdateClaimFailureLeavesRecordAndClaimsUnchanged(t *testing.T) {
	base, _ := newTestStore(t)
	a := insertClaimed(t, base, "alpha")
	insertClaimed(t, base, "beta")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wrapped := *base
	wrapped.api = cancelOnTxAPI{API: base.api, cancel: cancel}

	a.Data = map[string]any{"slug": "gamma"}
	a.Claims = map[string]string{"slug": "gamma"}
	err := wrapped.Update(ctx, a)
	if err == nil {
		t.Fatal("update reported success while its record transaction failed")
	}

	// A's record is unchanged: its slug alpha must still be claimed by A, and gamma must still be free.
	freshA, getErr := base.Get(context.Background(), "articles", a.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if freshA.Data["slug"] != "alpha" {
		t.Fatalf("record slug = %v, want alpha", freshA.Data["slug"])
	}
	if _, err := base.Insert(context.Background(), content.Record{
		Type: "articles", Data: map[string]any{"slug": "alpha"}, Claims: map[string]string{"slug": "alpha"},
	}); !errors.Is(err, content.ErrSlugClaimed) {
		t.Errorf("another record took alpha while A still shows alpha: err = %v, want ErrSlugClaimed", err)
	}
	insertClaimed(t, base, "gamma")
}

func TestDynamo_SetSlugClaimsPartialFailureLeavesNoOrphanClaims(t *testing.T) {
	base, _ := newTestStore(t)
	a := insertClaimed(t, base, "alpha")

	wrapped := *base
	wrapped.api = failSummaryWriteAPI{API: base.api, failTx: true}

	err := wrapped.SetSlugClaims(context.Background(), "articles", a.ID, map[string]string{"slug": "gamma"})
	if err == nil {
		t.Fatal("SetSlugClaims reported success despite injected write failure")
	}

	// Neither the released alpha nor the new gamma may be leaked or lost: alpha stays with A, gamma is free.
	if _, err := base.Insert(context.Background(), content.Record{
		Type: "articles", Data: map[string]any{"slug": "alpha"}, Claims: map[string]string{"slug": "alpha"},
	}); !errors.Is(err, content.ErrSlugClaimed) {
		t.Errorf("alpha claim was lost on failed SetSlugClaims: insert err = %v", err)
	}
	insertClaimed(t, base, "gamma")
}
