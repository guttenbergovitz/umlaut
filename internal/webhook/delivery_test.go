package webhook_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

type receivedRequest struct {
	body     []byte
	sig      string
	delivery string
	ctype    string
}

func TestSign_MatchesHMACSHA256AndHeaders(t *testing.T) {
	body := []byte(`{"hello":"world"}`)
	got := webhook.Sign("top-secret", body)
	if !strings.HasPrefix(got, "sha256=") || len(got) != len("sha256=")+64 {
		t.Fatalf("signature format = %q", got)
	}
	if got == webhook.Sign("other-secret", body) {
		t.Fatal("different secret produced the same signature")
	}
}

func TestRedactError_StripsAllURLs(t *testing.T) {
	msg := `Post "https://user:secretpw@receiver.example.com/hook?token=abc": dial tcp 127.0.0.1:443: connection refused`
	out := webhook.RedactError(msg)
	if strings.Contains(out, "receiver.example.com") || strings.Contains(out, "token=abc") || strings.Contains(out, "secretpw") {
		t.Fatalf("URL secret leaked in %q", out)
	}
	if !strings.Contains(out, "[url]") {
		t.Fatalf("expected [url] placeholder in %q", out)
	}
}

func TestLocalDispatcher_DeliversSignedPayloadAndRetriesBoundedly(t *testing.T) {
	var mu sync.Mutex
	var got []receivedRequest
	attemptsByDelivery := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		did := r.Header.Get(webhook.DeliveryHeader)
		attemptsByDelivery[did]++
		n := attemptsByDelivery[did]
		got = append(got, receivedRequest{body: b, sig: r.Header.Get(webhook.SignatureHeader), delivery: did, ctype: r.Header.Get("Content-Type")})
		mu.Unlock()
		if strings.Contains(string(b), `"id":"flaky"`) && n < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	set, err := webhook.NewSet([]webhook.Target{
		{Name: "receiver", URL: srv.URL, Secret: "hmac-secret", Events: []string{content.ChangePublished}},
	})
	if err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	disp := webhook.NewLocal(t.Context(), set, hist, webhook.LocalOptions{Backoff: []time.Duration{time.Millisecond, time.Millisecond}})

	flaky := content.PublicChange{Event: content.ChangePublished, Type: "pages", ID: "flaky", Version: "10", At: time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)}
	ok := content.PublicChange{Event: content.ChangePublished, Type: "pages", ID: "ok", Version: "11", At: time.Date(2026, 12, 28, 10, 0, 1, 0, time.UTC)}
	draftSave := content.PublicChange{Event: "draft.saved", Type: "pages", ID: "draft", Version: "12", At: time.Now()}
	for _, ev := range []content.PublicChange{flaky, ok, draftSave} {
		if err = disp.NotifyPublicChange(t.Context(), ev); err != nil {
			t.Fatalf("NotifyPublicChange: %v", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = disp.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 4 { // flaky: 3 attempts (succeeds on 3rd), ok: 1 attempt
		t.Fatalf("received %d HTTP POSTs, want 4 (%+v)", len(got), got)
	}
	for _, r := range got {
		if r.sig != webhook.Sign("hmac-secret", r.body) {
			t.Fatalf("invalid HMAC signature on %s", r.body)
		}
		if r.delivery == "" || r.ctype != "application/json" {
			t.Fatalf("missing headers: %+v", r)
		}
	}

	recent, err := hist.RecentDeliveries(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 {
		t.Fatalf("history rows = %d (%+v), want 2 (draftSave must not deliver)", len(recent), recent)
	}
	for _, d := range recent {
		if d.Status != webhook.StatusDelivered || d.Webhook != "receiver" {
			t.Fatalf("unexpected delivery row: %+v", d)
		}
	}
	// Flaky delivery took 3 attempts; ok took 1.
	attempts := map[int]bool{}
	for _, d := range recent {
		attempts[d.Attempts] = true
	}
	if !attempts[3] || !attempts[1] {
		t.Fatalf("expected attempt counts 3 and 1, got %v", recent)
	}
}

func TestLocalDispatcher_RecordsFinalFailureAndNeverLeaksURLOrSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	set, err := webhook.NewSet([]webhook.Target{{Name: "broken", URL: srv.URL, Secret: "super-private-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	disp := webhook.NewLocal(t.Context(), set, hist, webhook.LocalOptions{MaxAttempts: 2, Backoff: []time.Duration{time.Millisecond}})
	if err = disp.NotifyPublicChange(t.Context(), content.PublicChange{Event: content.ChangeUnpublished, Type: "pages", ID: "p1", Version: "5", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err = disp.Close(ctx); err != nil {
		t.Fatal(err)
	}

	recent, err := hist.RecentDeliveries(t.Context(), 100)
	if err != nil || len(recent) != 1 {
		t.Fatalf("history = (%+v, %v)", recent, err)
	}
	d := recent[0]
	if d.Status != webhook.StatusFailed || d.Attempts != 2 {
		t.Fatalf("delivery row = %+v, want failed after 2 attempts", d)
	}
	encoded, _ := json.Marshal(recent)
	if strings.Contains(string(encoded), srv.URL) || strings.Contains(string(encoded), "super-private-secret") {
		t.Fatalf("history leaked URL or secret: %s", encoded)
	}
}

func TestConsumer_BoundsRetriesByReceiveCountAndKeepsStableDeliveryHeader(t *testing.T) {
	var mu sync.Mutex
	var seenDeliveries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		seenDeliveries = append(seenDeliveries, r.Header.Get(webhook.DeliveryHeader))
		mu.Unlock()
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	set, err := webhook.NewSet([]webhook.Target{{Name: "hook", URL: srv.URL, Secret: "s"}})
	if err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	cons := webhook.NewConsumer(set, hist, webhook.ConsumerOptions{MaxAttempts: 3, RequestTimeout: 2 * time.Second})

	payload := json.RawMessage(`{"event":"record.published","type":"pages","id":"p1","version":"42","at":"2026-12-28T10:00:00Z"}`)
	baseID := webhook.NewDeliveryID(time.Now())
	for rc := 1; rc <= 3; rc++ {
		failed := cons.Handle(t.Context(), []webhook.Message{
			{ID: fmt.Sprintf("sqs-%d", rc), DeliveryID: baseID, Webhook: "hook", Payload: payload, ReceiveCount: rc},
		})
		if rc < 3 && len(failed) != 1 {
			rows, _ := hist.RecentDeliveries(t.Context(), 10)
			t.Fatalf("receive count %d: expected message to be redelivered, got %v; history=%+v", rc, failed, rows)
		}
		if rc == 3 && len(failed) != 0 {
			t.Fatalf("attempt 3 must stop redelivery and record final failure, got failures %v", failed)
		}
	}
	recent, err := hist.RecentDeliveries(t.Context(), 10)
	if err != nil || len(recent) != 1 {
		t.Fatalf("history = (%+v, %v), want 1 upserted row", recent, err)
	}
	if recent[0].Status != webhook.StatusFailed || recent[0].Attempts != 3 {
		t.Fatalf("final row = %+v", recent[0])
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seenDeliveries) != 3 || seenDeliveries[0] != baseID || seenDeliveries[2] != baseID {
		t.Fatalf("delivery ID header changed across retries: %v", seenDeliveries)
	}
}

type fakeSQS struct {
	mu    sync.Mutex
	input []*sqs.SendMessageInput
	err   error
}

func (f *fakeSQS) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	f.input = append(f.input, in)
	return &sqs.SendMessageOutput{}, nil
}

func TestSQSDispatcher_HandsOffBeforeReturnWithoutURLsOrSecretsInMessage(t *testing.T) {
	set, err := webhook.NewSet([]webhook.Target{
		{Name: "one", URL: "https://one.example.com/secret-path", Secret: "secret-one", Events: []string{content.ChangePublished}},
		{Name: "two", URL: "https://two.example.com", Secret: "secret-two", Events: []string{content.ChangePublished}},
	})
	if err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	api := &fakeSQS{}
	disp, err := webhook.NewSQS(set, api, "https://sqs.us-east-1.amazonaws.com/123/wh", hist)
	if err != nil {
		t.Fatal(err)
	}
	ev := content.PublicChange{Event: content.ChangePublished, Type: "pages", ID: "p1", Version: "99", At: time.Date(2026, 12, 28, 11, 0, 0, 0, time.UTC)}
	if err = disp.NotifyPublicChange(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
	if len(api.input) != 2 {
		t.Fatalf("SendMessage calls = %d, want 2", len(api.input))
	}
	for _, in := range api.input {
		msg := awsString(in.MessageBody)
		if strings.Contains(msg, "secret-path") || strings.Contains(msg, "secret-one") || strings.Contains(msg, "secret-two") {
			t.Fatalf("SQS message leaked URL or secret: %s", msg)
		}
		if !strings.Contains(msg, `"version":"99"`) {
			t.Fatalf("SQS message missing version payload: %s", msg)
		}
	}

	// Queue outage: history records the failed handoff and NotifyPublicChange returns the error.
	api.err = errors.New("SQS unavailable")
	err = disp.NotifyPublicChange(t.Context(), content.PublicChange{Event: content.ChangePublished, Type: "pages", ID: "p2", Version: "100", At: time.Now()})
	if err == nil {
		t.Fatal("expected error from SQS handoff failure")
	}
	recent, herr := hist.RecentDeliveries(t.Context(), 10)
	if herr != nil || len(recent) != 2 {
		t.Fatalf("history after handoff failure = (%+v, %v)", recent, herr)
	}
}

func TestMemoryHistory_KeepsOnlyLatest100NewestFirst(t *testing.T) {
	h := webhook.NewMemoryHistory()
	ctx := context.Background()
	for i := 1; i <= 130; i++ {
		d := webhook.Delivery{
			ID:      webhook.NewDeliveryID(time.Unix(0, int64(i))),
			At:      time.Unix(0, int64(i)),
			Webhook: "w", Event: content.ChangePublished, Status: webhook.StatusDelivered, Attempts: 1,
		}
		if err := h.RecordDelivery(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	// Update an old row still within the window.
	items, err := h.RecentDeliveries(ctx, 0)
	if err != nil || len(items) != 100 {
		t.Fatalf("expected 100 rows, got %d (%v)", len(items), err)
	}
	if items[0].At.UnixNano() != 130 || items[len(items)-1].At.UnixNano() != 31 {
		t.Fatalf("wrong range of newest rows: first=%d last=%d", items[0].At.UnixNano(), items[len(items)-1].At.UnixNano())
	}
}

func awsString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
