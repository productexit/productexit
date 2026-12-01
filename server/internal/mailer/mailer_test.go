package mailer_test

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime/quotedprintable"
	"regexp"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
)

type fakeSettings map[string]string

func (f fakeSettings) Get(k string) string { return f[k] }

func TestSendDeliversMessage(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "Product Exit <no-reply@example.com>"})
	if err := m.Send(context.Background(), "alex@example.com", "Hello\r\nBcc: evil@example.com", "line one\nline two"); err != nil {
		t.Fatalf("send: %v", err)
	}
	msgs := srv.Messages()
	if len(msgs) != 1 {
		t.Fatalf("got %d messages", len(msgs))
	}
	msg := msgs[0]
	if !strings.Contains(msg, "To: <alex@example.com>") || !strings.Contains(msg, "line one\r\nline two") {
		t.Fatalf("unexpected message:\n%s", msg)
	}
	if strings.Contains(msg, "\r\nBcc:") {
		t.Fatalf("subject injected a header:\n%s", msg)
	}
}

func TestSendNotConfigured(t *testing.T) {
	m := mailer.New(fakeSettings{})
	if m.Configured() {
		t.Fatal("Configured() = true with no settings")
	}
	if err := m.Send(context.Background(), "a@example.com", "s", "b"); !errors.Is(err, mailer.ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestSendRejectsBadRecipient(t *testing.T) {
	m := mailer.New(fakeSettings{"SMTP_HOST": "127.0.0.1", "EMAIL_FROM": "no-reply@example.com"})
	if err := m.Send(context.Background(), "not an email", "s", "b"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestSendWithAttachments(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com"})
	pdf := []byte("%PDF-1.4 fake")
	err := m.SendWithAttachments(context.Background(), "alex@example.com", "Your NDA", "See attached.",
		[]mailer.Attachment{{Filename: "nda\r\n.pdf", ContentType: "application/pdf", Data: pdf}})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	msg := srv.Messages()[0]
	for _, want := range []string{
		"Content-Type: multipart/mixed; boundary=",
		"See attached.",
		`Content-Disposition: attachment; filename=nda.pdf`,
		base64.StdEncoding.EncodeToString(pdf),
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message lacks %q:\n%s", want, msg)
		}
	}
}

func TestLongBodyIsQuotedPrintableWithMessageID(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "Product Exit <no-reply@example.com>"})
	long := strings.Repeat("abcdefghij", 200) + " caf\u00e9"
	if err := m.Send(context.Background(), "alex@example.com", "Long", long); err != nil {
		t.Fatalf("send: %v", err)
	}
	msg := srv.Messages()[0]
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok {
		t.Fatalf("no header/body split:\n%s", msg)
	}
	for _, line := range strings.Split(msg, "\r\n") {
		if len(line) > 76 {
			t.Fatalf("line of %d bytes: %.80s", len(line), line)
		}
	}
	if !strings.Contains(head, "Content-Transfer-Encoding: quoted-printable") || strings.Contains(head, "8bit") {
		t.Fatalf("unexpected encoding header:\n%s", head)
	}
	re := regexp.MustCompile(`(?m)^Message-ID: <[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}@example\.com>$`)
	if !re.MatchString(strings.ReplaceAll(head, "\r", "")) {
		t.Fatalf("missing Message-ID:\n%s", head)
	}
	if strings.Contains(head, "Message-ID: <alex") {
		t.Fatal("Message-ID leaks the recipient")
	}
	dec, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if strings.TrimRight(string(dec), "\r\n") != long {
		t.Fatal("body did not round-trip")
	}
}

func TestSTARTTLSOfferedIsUsed(t *testing.T) {
	srv := mailertest.StartTLS(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com", "SMTP_REQUIRE_TLS": "true"}).WithRootCAs(srv.Roots)
	if err := m.Send(context.Background(), "alex@example.com", "s", "secret body"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if got := len(srv.Messages()); got != 1 {
		t.Fatalf("got %d messages", got)
	}
	// Only EHLO and STARTTLS may travel in clear text; MAIL/RCPT/DATA must not.
	if n := srv.PlainCommands(); n != 2 {
		t.Fatalf("%d commands were sent before TLS, want 2 (EHLO, STARTTLS)", n)
	}
}

func TestRequireTLSRefusesWithoutSTARTTLS(t *testing.T) {
	for name, set := range map[string]fakeSettings{
		"explicit":   {"SMTP_REQUIRE_TLS": "true"},
		"production": {"APP_ENV": "production"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := mailertest.Start(t)
			set["SMTP_HOST"], set["SMTP_PORT"], set["EMAIL_FROM"] = srv.Host, srv.Port, "no-reply@example.com"
			err := mailer.New(set).Send(context.Background(), "alex@example.com", "s", "b")
			if !errors.Is(err, mailer.ErrTLSRequired) {
				t.Fatalf("err = %v, want ErrTLSRequired", err)
			}
			if len(srv.Messages()) != 0 {
				t.Fatal("a message was delivered in clear text")
			}
		})
	}
}

func TestRequireTLSOffSendsInClear(t *testing.T) {
	for name, extra := range map[string]string{"unset": "", "explicit false in production": "false"} {
		t.Run(name, func(t *testing.T) {
			srv := mailertest.Start(t)
			set := fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com"}
			if extra != "" {
				set["SMTP_REQUIRE_TLS"], set["APP_ENV"] = extra, "production"
			}
			if err := mailer.New(set).Send(context.Background(), "alex@example.com", "s", "b"); err != nil {
				t.Fatalf("send: %v", err)
			}
			if len(srv.Messages()) != 1 {
				t.Fatal("message not delivered")
			}
		})
	}
}

func TestSendMessageMultipartAlternative(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "Product Exit <no-reply@example.com>"})
	err := m.SendMessage(context.Background(), mailer.Message{
		To: "alex@example.com", Subject: "Hi", Body: "plain words", HTML: "<p>html words</p>",
		Headers: map[string]string{"List-Unsubscribe": "<https://x.example/u>", "List-Unsubscribe-Post": "List-Unsubscribe=One-Click"},
	})
	if err != nil {
		t.Fatal(err)
	}
	msg := srv.Messages()[0]
	for _, want := range []string{"Content-Type: multipart/alternative; boundary=", "Content-Type: text/plain; charset=UTF-8", "Content-Type: text/html; charset=UTF-8",
		"plain words", "<p>html words</p>", "List-Unsubscribe: <https://x.example/u>", "List-Unsubscribe-Post: List-Unsubscribe=One-Click", "Message-ID: <"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q:\n%s", want, msg)
		}
	}
	if strings.Index(msg, "text/plain") > strings.Index(msg, "text/html") {
		t.Fatal("text part must come before the HTML part")
	}
}

func TestSendMessageHTMLWithAttachment(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com"})
	err := m.SendMessage(context.Background(), mailer.Message{To: "a@example.com", Subject: "s", Body: "b", HTML: "<p>h</p>",
		Files: []mailer.Attachment{{Filename: "a.pdf", ContentType: "application/pdf", Data: []byte("x")}}})
	if err != nil {
		t.Fatal(err)
	}
	msg := srv.Messages()[0]
	if !strings.Contains(msg, "multipart/mixed") || !strings.Contains(msg, "multipart/alternative") || !strings.Contains(msg, "text/html") || !strings.Contains(msg, "a.pdf") {
		t.Fatalf("unexpected message:\n%s", msg)
	}
}

func TestSendsReuseOneConnection(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com"})
	t.Cleanup(func() { _ = m.Close() })
	for i := 0; i < 5; i++ {
		if err := m.Send(context.Background(), "alex@example.com", "s", "b"); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if n := len(srv.Messages()); n != 5 {
		t.Fatalf("got %d messages", n)
	}
	if n := srv.Connections(); n != 1 {
		t.Fatalf("opened %d connections, want 1", n)
	}
}

func TestDroppedConnectionReconnects(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com"})
	t.Cleanup(func() { _ = m.Close() })
	if err := m.Send(context.Background(), "alex@example.com", "one", "b"); err != nil {
		t.Fatal(err)
	}
	srv.DropConnections()
	if err := m.Send(context.Background(), "alex@example.com", "two", "b"); err != nil {
		t.Fatalf("send after drop: %v", err)
	}
	if n, c := len(srv.Messages()), srv.Connections(); n != 2 || c != 2 {
		t.Fatalf("messages=%d connections=%d, want 2 and 2", n, c)
	}
}

func TestCloseThenSendReopens(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(fakeSettings{"SMTP_HOST": srv.Host, "SMTP_PORT": srv.Port, "EMAIL_FROM": "no-reply@example.com"})
	if err := m.Send(context.Background(), "alex@example.com", "s", "b"); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil && !strings.Contains(err.Error(), "closed") {
		t.Fatalf("close: %v", err)
	}
	if err := m.Send(context.Background(), "alex@example.com", "s", "b"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if c := srv.Connections(); c != 2 {
		t.Fatalf("connections=%d, want 2", c)
	}
}
