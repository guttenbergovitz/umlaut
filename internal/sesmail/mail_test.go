package sesmail_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/guttenbergovitz/umlaut/internal/sesmail"
)

type fakeSES struct {
	in  *sesv2.SendEmailInput
	err error
}

func (f *fakeSES) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.in = in
	if f.err != nil {
		return nil, f.err
	}
	return &sesv2.SendEmailOutput{MessageId: aws.String("msg-1")}, nil
}

func TestSESv2Mailer_SendsPlainTextUTF8AndPropagatesError(t *testing.T) {
	f := &fakeSES{}
	m, err := sesmail.NewWithClient(f, "mailer@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Send(t.Context(), []string{"editor@example.com"}, "Subject ąę", "Body ąę"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	in := f.in
	if in == nil || aws.ToString(in.FromEmailAddress) != "mailer@example.org" {
		t.Fatalf("FromEmailAddress = %v", in)
	}
	if in.Destination == nil || len(in.Destination.ToAddresses) != 1 || in.Destination.ToAddresses[0] != "editor@example.com" {
		t.Fatalf("Destination = %+v", in.Destination)
	}
	if in.Content == nil || in.Content.Simple == nil || aws.ToString(in.Content.Simple.Subject.Data) != "Subject ąę" || aws.ToString(in.Content.Simple.Body.Text.Data) != "Body ąę" {
		t.Fatalf("Content = %+v", in.Content)
	}

	f.err = errors.New("MessageRejected: Email address is not verified")
	err = m.Send(t.Context(), []string{"editor@example.com"}, "s", "b")
	if err == nil || !strings.Contains(err.Error(), "MessageRejected") {
		t.Fatalf("expected SES error propagated, got %v", err)
	}

	if err := m.Send(t.Context(), nil, "s", "b"); err == nil {
		t.Fatal("expected error for empty recipients")
	}
	if _, err := sesmail.NewWithClient(f, ""); err == nil {
		t.Fatal("expected error for empty sender address")
	}
}
