package forms

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

// mailTimeout bounds one delivery, which the visitor waits for.
const mailTimeout = 10 * time.Second

// Mailer sends notifications through one SMTP server.
type Mailer struct {
	addr, host, user, password string
	implicit                   bool // TLS from the first byte, as on port 465
	from                       *mail.Address
}

// NewMailer reads smtp://user:password@host:port, or smtps:// for TLS from the start.
func NewMailer(server, from string) (*Mailer, error) {
	u, err := url.Parse(server)
	if err != nil {
		return nil, errors.New("the SMTP address cannot be parsed") // the error would repeat the password
	}
	if (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Hostname() == "" {
		return nil, errors.New("the SMTP address must look like smtp://host:port or smtps://host:port")
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("sender address %q: %w", from, err)
	}
	m := &Mailer{host: u.Hostname(), implicit: u.Scheme == "smtps", from: sender, user: u.User.Username()}
	m.password, _ = u.User.Password()
	port := u.Port()
	if port == "" {
		port = "587"
		if m.implicit {
			port = "465"
		}
	}
	m.addr = net.JoinHostPort(m.host, port)
	return m, nil
}

// Notify mails one submission to the form's recipients. Nothing the visitor sent reaches a header
// or chooses who receives it.
func (m *Mailer) Notify(ctx context.Context, form Form, sub Submission) error {
	ctx, cancel := context.WithTimeout(ctx, mailTimeout)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", m.addr)
	if err != nil {
		return fmt.Errorf("smtp connect: %w", err)
	}
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return errors.Join(err, conn.Close())
	}
	secure := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}
	if m.implicit {
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return errors.Join(fmt.Errorf("smtp greeting: %w", err), conn.Close())
	}
	defer func() { _ = c.Close() }()
	if !m.implicit {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err = c.StartTLS(secure); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		} else if m.host != "localhost" && m.host != "127.0.0.1" && m.host != "::1" {
			return errors.New("smtp: the server offers no TLS; submissions are not sent unencrypted")
		}
	}
	if m.user != "" {
		if err = c.Auth(smtp.PlainAuth("", m.user, m.password, m.host)); err != nil {
			return fmt.Errorf("smtp sign in: %w", err)
		}
	}
	if err = c.Mail(m.from.Address); err != nil {
		return fmt.Errorf("smtp sender: %w", err)
	}
	for _, to := range form.Notify {
		if err = c.Rcpt(to); err != nil {
			return fmt.Errorf("smtp recipient: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(m.message(form, sub)); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	return c.Quit()
}

func (m *Mailer) message(form Form, sub Submission) []byte {
	var out strings.Builder
	_, domain, _ := strings.Cut(m.from.Address, "@")
	fmt.Fprintf(&out, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\n",
		m.from, strings.Join(form.Notify, ", "), mime.QEncoding.Encode("utf-8", "New submission: "+form.Key),
		sub.CreatedAt.Format(time.RFC1123Z), rand.Text(), domain)
	out.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	body := quotedprintable.NewWriter(&out)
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
		_, _ = fmt.Fprintf(body, "%s: %v\n", label, value) // the builder cannot fail
	}
	_ = body.Close()
	return []byte(out.String())
}
