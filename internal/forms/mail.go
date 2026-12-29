package forms

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// MailSender sends plain-text mail. Both smtpmail.Mailer and sesmail.Mailer satisfy it (ADR 0072).
type MailSender interface {
	Send(ctx context.Context, to []string, subject, body string) error
}

// notify mails one submission to the form's recipients. Nothing the visitor sent reaches a header
// or chooses who receives it.
func notify(ctx context.Context, m MailSender, form Form, sub Submission) error {
	var body strings.Builder
	fmt.Fprintf(&body, "Received %s\n\n", sub.CreatedAt.Format(time.RFC1123Z))
	for _, name := range form.Fields.FieldNames() {
		value, sent := sub.Data[name]
		if !sent {
			continue
		}
		label := form.Fields.Fields[name].Label
		if label == "" {
			label = name
		}
		if many, ok := value.([]any); ok {
			parts := make([]string, len(many))
			for i, v := range many {
				parts[i] = fmt.Sprint(v)
			}
			value = strings.Join(parts, ", ")
		}
		fmt.Fprintf(&body, "%s: %v\n", label, value)
	}
	return m.Send(ctx, form.Notify, "New submission: "+form.Key, body.String())
}
