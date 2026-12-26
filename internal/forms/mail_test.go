package forms

import (
	"bufio"
	"io"
	"mime/quotedprintable"
	"net"
	"net/textproto"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// fakeSMTP accepts one message without TLS and hands over the recipients and the message.
func fakeSMTP(t *testing.T) (string, <-chan string) {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	got := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r := textproto.NewReader(bufio.NewReader(conn))
		say := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
		say("220 fake")
		var message strings.Builder
		for {
			line, err := r.ReadLine()
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "DATA"):
				say("354 go on")
				body, err := r.ReadDotBytes()
				if err != nil {
					return
				}
				message.Write(body)
				got <- message.String()
				say("250 ok")
			case strings.HasPrefix(line, "RCPT"):
				message.WriteString(line + "\n")
				say("250 ok")
			case strings.HasPrefix(line, "QUIT"):
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return l.Addr().String(), got
}

func testForm(t *testing.T) Form {
	t.Helper()
	set, err := Load([]byte(`
forms:
  contact:
    retention_days: 1
    notify: ["Office <office@example.org>"]
    fields:
      body: {type: textarea, label: Message}
      topic: {type: select, options: [a, b], multiple: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	form, _ := set.Get("contact")
	return form
}

func TestMailer_SendsWhatWasSubmittedToTheDeclaredAddressOnly(t *testing.T) {
	addr, got := fakeSMTP(t)
	mailer, err := NewMailer("smtp://"+addr, "cms@example.org")
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"body": "zażółć\r\nBcc: evil@example.org\r\n.\r\nstill here", "topic": []any{"a", "b"}}
	if err = mailer.Notify(t.Context(), testForm(t), Submission{Data: data}); err != nil {
		t.Fatal(err)
	}
	message := <-got
	head, body, _ := strings.Cut(message, "\n\n")
	if !strings.Contains(head, "RCPT TO:<office@example.org>") || strings.Count(head, "RCPT") != 1 {
		t.Errorf("recipients: %s", head)
	}
	if strings.Contains(head, "evil") || !strings.Contains(head, "Subject: New submission: contact") {
		t.Errorf("headers: %s", head)
	}
	plain, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Message: zażółć", "still here", "topic: a, b"} {
		if !strings.Contains(string(plain), want) {
			t.Errorf("body lacks %q: %s", want, plain)
		}
	}
}

func TestMailer_DoesNotSendPersonalDataUnencryptedAcrossTheNetwork(t *testing.T) {
	addr, got := fakeSMTP(t)
	mailer, err := NewMailer("smtp://"+addr, "cms@example.org")
	if err != nil {
		t.Fatal(err)
	}
	mailer.host = "mail.example.org" // as if the server were elsewhere
	err = mailer.Notify(t.Context(), testForm(t), Submission{Data: map[string]any{}})
	if err == nil || len(got) != 0 {
		t.Errorf("err = %v, sent = %d", err, len(got))
	}
}

func TestNewMailer_AndNotify_RefuseBadSettings(t *testing.T) {
	for _, bad := range [][2]string{{"http://x", "a@example.org"}, {"smtp://", "a@example.org"}, {"smtp://x", "nobody"}} {
		if _, err := NewMailer(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	_, err := Load([]byte("forms:\n  f:\n    retention_days: 1\n    notify: [nobody]\n    fields: {a: {type: " + string(schema.Text) + "}}\n"))
	if err == nil {
		t.Error("a bad recipient was accepted")
	}
}
