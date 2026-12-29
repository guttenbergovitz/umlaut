// Package sesmail sends plain-text e-mail through the Amazon SES v2 HTTPS API using IAM credentials
// (ADR 0072). It avoids SMTP password secrets, SMTP port limits and VPC/NAT dependencies on Lambda.
package sesmail

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

// SESAPI is the SES v2 client operation used by the mailer. *sesv2.Client satisfies it.
type SESAPI interface {
	SendEmail(ctx context.Context, in *sesv2.SendEmailInput, opts ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

// Mailer sends plain-text messages through SES v2. Safe for concurrent use (the AWS client is concurrent).
type Mailer struct {
	client SESAPI
	from   string
}

// NewWithClient builds a mailer around an SES v2 API client and a verified sender address.
func NewWithClient(client SESAPI, from string) (*Mailer, error) {
	if client == nil || strings.TrimSpace(from) == "" || !strings.Contains(from, "@") {
		return nil, errors.New("sesmail: SES v2 client and a valid sender address are required")
	}
	return &Mailer{client: client, from: strings.TrimSpace(from)}, nil
}

// Send sends one plain-text UTF-8 message to to. The signature matches admin.Mailer and forms.MailSender.
func (m *Mailer) Send(ctx context.Context, to []string, subject, body string) error {
	var rcpt []string
	for _, addr := range to {
		if s := strings.TrimSpace(addr); s != "" {
			rcpt = append(rcpt, s)
		}
	}
	if len(rcpt) == 0 {
		return errors.New("sesmail: no recipients given")
	}
	const charset = "UTF-8"
	_, err := m.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(m.from),
		Destination:      &types.Destination{ToAddresses: rcpt},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{Data: aws.String(subject), Charset: aws.String(charset)},
				Body:    &types.Body{Text: &types.Content{Data: aws.String(body), Charset: aws.String(charset)}},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("ses send email: %w", err)
	}
	return nil
}
