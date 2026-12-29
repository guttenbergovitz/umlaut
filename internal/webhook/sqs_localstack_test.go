package webhook_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
)

// TestSQS_DispatcherToConsumerRoundTripOnLocalStack exercises the real SQS queue handoff and receive
// path against LocalStack SQS. It is skipped without UMLAUT_SQS_ENDPOINT and runs in CI's localstack job.
func TestSQS_DispatcherToConsumerRoundTripOnLocalStack(t *testing.T) {
	endpoint := os.Getenv("UMLAUT_SQS_ENDPOINT")
	if endpoint == "" {
		t.Skip("UMLAUT_SQS_ENDPOINT is not set; start LocalStack with SQS to run the SQS webhook tests")
	}
	ctx := context.Background()
	cfg, err := awscfg.LoadDefaultConfig(ctx,
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	client := sqs.NewFromConfig(cfg, func(o *sqs.Options) { o.BaseEndpoint = &endpoint })
	queueName := "umlaut-wh-test-" + strings.ToLower(fmt.Sprint(time.Now().UnixNano()))
	created, err := client.CreateQueue(ctx, &sqs.CreateQueueInput{QueueName: &queueName})
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	queueURL := *created.QueueUrl
	t.Cleanup(func() {
		_, _ = client.DeleteQueue(context.Background(), &sqs.DeleteQueueInput{QueueUrl: &queueURL})
	})

	const secret = "sqs-webhook-hmac-secret"
	var mu sync.Mutex
	var received [][]byte
	var receivedSigs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		received = append(received, b)
		receivedSigs = append(receivedSigs, r.Header.Get(webhook.SignatureHeader))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	set, err := webhook.NewSet([]webhook.Target{{Name: "sqs-receiver", URL: srv.URL, Secret: secret}})
	if err != nil {
		t.Fatal(err)
	}
	hist := webhook.NewMemoryHistory()
	disp, err := webhook.NewSQS(set, client, queueURL, hist)
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(testWebhookModel(t), content.NewMemoryRepository())
	svc.SetChangeNotifier(disp)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "From SQS"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}

	// The SQS message is already on the queue before Publish returned. Pull it as an SQS worker would.
	out, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:                    &queueURL,
		MaxNumberOfMessages:         10,
		WaitTimeSeconds:             5,
		MessageAttributeNames:       []string{"All"},
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{types.MessageSystemAttributeNameAll},
	})
	if err != nil {
		t.Fatalf("ReceiveMessage: %v", err)
	}
	if len(out.Messages) != 1 {
		t.Fatalf("received %d SQS messages, want 1", len(out.Messages))
	}
	m := out.Messages[0]
	attrs := map[string]string{}
	for k, v := range m.Attributes {
		attrs[string(k)] = v
	}
	sqsEv := events.SQSEvent{Records: []events.SQSMessage{{
		MessageId: aws.ToString(m.MessageId), Body: aws.ToString(m.Body), Attributes: attrs,
	}}}
	cons := webhook.NewConsumer(set, hist, webhook.ConsumerOptions{})
	batch := webhook.HandleSQSEvent(ctx, sqsEv, cons)
	if len(batch.BatchItemFailures) != 0 {
		t.Fatalf("unexpected batch failures: %+v", batch)
	}
	for _, rm := range out.Messages {
		if _, derr := client.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: &queueURL, ReceiptHandle: rm.ReceiptHandle}); derr != nil {
			t.Fatal(derr)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("receiver got %d POSTs, want 1", len(received))
	}
	if receivedSigs[0] != webhook.Sign(secret, received[0]) {
		t.Fatal("SQS-delivered webhook has invalid HMAC signature")
	}
	if !strings.Contains(string(received[0]), `"version":"`) {
		t.Fatalf("payload missing version: %s", received[0])
	}
}

func testWebhookModel(t *testing.T) *schema.Model {
	t.Helper()
	model, err := schema.Load([]byte(`
collections:
  articles:
    fields:
      title: {type: text, required: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	return model
}
