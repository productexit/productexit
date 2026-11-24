package mailer_test

import (
	"context"
	"encoding/base64"
	"errors"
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
