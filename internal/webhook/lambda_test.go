package webhook_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

func TestHandleSQSEvent_MapsBatchItemsAndApproximateReceiveCount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	set, err := webhook.NewSet([]webhook.Target{{Name: "wh", URL: srv.URL, Secret: "s"}})
	if err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	cons := webhook.NewConsumer(set, hist, webhook.ConsumerOptions{MaxAttempts: 4})

	ev := events.SQSEvent{Records: []events.SQSMessage{
		{
			MessageId:  "m-1",
			Body:       `{"delivery_id":"d-1","webhook":"wh","payload":{"event":"record.published","type":"pages","id":"p","version":"1","at":"2026-12-28T10:00:00Z"}}`,
			Attributes: map[string]string{"ApproximateReceiveCount": "1"},
		},
		{
			MessageId:  "m-bad",
			Body:       `not-json`,
			Attributes: map[string]string{"ApproximateReceiveCount": "2"},
		},
	}}
	out := webhook.HandleSQSEvent(t.Context(), ev, cons)
	if len(out.BatchItemFailures) != 2 {
		t.Fatalf("expected 2 batch item failures (retry + malformed), got %+v", out)
	}
	ids := map[string]bool{}
	for _, f := range out.BatchItemFailures {
		ids[f.ItemIdentifier] = true
	}
	if !ids["m-1"] || !ids["m-bad"] {
		t.Fatalf("unexpected failed identifiers: %+v", out.BatchItemFailures)
	}

	// On receive count 4 the receiver failure is final: recorded failed and acknowledged.
	last := events.SQSEvent{Records: []events.SQSMessage{{
		MessageId:  "m-1",
		Body:       ev.Records[0].Body,
		Attributes: map[string]string{"ApproximateReceiveCount": "4"},
	}}}
	if fin := webhook.HandleSQSEvent(t.Context(), last, cons); len(fin.BatchItemFailures) != 0 {
		t.Fatalf("attempt 4 must acknowledge, got %+v", fin.BatchItemFailures)
	}
	rows, _ := hist.RecentDeliveries(t.Context(), 10)
	found := false
	for _, r := range rows {
		if r.ID == "d-1" && r.Status == webhook.StatusFailed && r.Attempts == 4 {
			found = true
		}
	}
	if !found {
		t.Fatalf("final failed row not found in %+v", rows)
	}
}
