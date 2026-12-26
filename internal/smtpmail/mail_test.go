package smtpmail

import (
	"bufio"
	"io"
	"mime/quotedprintable"
	"net"
	"net/textproto"
	"strings"
	"testing"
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

func TestSend_ReachesTheNamedRecipientsAndKeepsTextOutOfTheHeaders(t *testing.T) {
	addr, got := fakeSMTP(t)
	mailer, err := NewMailer("smtp://"+addr, "cms@example.org")
	if err != nil {
		t.Fatal(err)
	}
	text := "zażółć\r\nBcc: evil@example.org\r\n.\r\nstill here"
	if err = mailer.Send(t.Context(), []string{"office@example.org"}, "Hello", text); err != nil {
		t.Fatal(err)
	}
	head, body, _ := strings.Cut(<-got, "\n\n")
	if !strings.Contains(head, "RCPT TO:<office@example.org>") || strings.Count(head, "RCPT") != 1 {
		t.Errorf("recipients: %s", head)
	}
	if strings.Contains(head, "evil") || !strings.Contains(head, "Subject: Hello") {
		t.Errorf("headers: %s", head)
	}
	plain, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"zażółć", "still here"} {
		if !strings.Contains(string(plain), want) {
			t.Errorf("body lacks %q: %s", want, plain)
		}
	}
}

func TestSend_DoesNotCrossTheNetworkUnencrypted(t *testing.T) {
	addr, got := fakeSMTP(t)
	mailer, err := NewMailer("smtp://"+addr, "cms@example.org")
	if err != nil {
		t.Fatal(err)
	}
	mailer.host = "mail.example.org" // as if the server were elsewhere
	if err = mailer.Send(t.Context(), []string{"a@example.org"}, "s", "b"); err == nil || len(got) != 0 {
		t.Errorf("err = %v, sent = %d", err, len(got))
	}
}

func TestNewMailer_RefusesBadSettings(t *testing.T) {
	for _, bad := range [][2]string{{"http://x", "a@example.org"}, {"smtp://", "a@example.org"}, {"smtp://x", "nobody"}} {
		if _, err := NewMailer(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
