// Package mailer sends plain-text email over SMTP. Settings are read on every
// send, so an admin's change applies without a restart.
package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"sort"
	"strings"
	"time"
)

// ErrNotConfigured means no SMTP host or From address is set.
var ErrNotConfigured = errors.New("email is not configured: set the SMTP host and From address")

// Settings reads configuration values by name.
type Settings interface{ Get(key string) string }

// Mailer sends email.
type Mailer struct {
	settings Settings
	timeout  time.Duration
}

// New creates a Mailer that reads SMTP_HOST, SMTP_PORT, SMTP_USERNAME,
// SMTP_PASSWORD and EMAIL_FROM from settings.
func New(settings Settings) *Mailer {
	return &Mailer{settings: settings, timeout: 20 * time.Second}
}

// Configured reports whether a send could be attempted.
func (m *Mailer) Configured() bool {
	return m != nil && m.settings != nil && m.settings.Get("SMTP_HOST") != "" && m.settings.Get("EMAIL_FROM") != ""
}

// Attachment is a file sent with a message.
type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// Send delivers one message to one recipient.
func (m *Mailer) Send(ctx context.Context, to, subject, body string) error {
	return m.SendWithAttachments(ctx, to, subject, body, nil)
}

// SendWithAttachments delivers one message with files attached.
func (m *Mailer) SendWithAttachments(ctx context.Context, to, subject, body string, files []Attachment) error {
	return m.SendMessage(ctx, Message{To: to, Subject: subject, Body: body, Files: files})
}

// Message is one email. Headers are extra header lines such as List-Unsubscribe.
type Message struct {
	To, Subject, Body string
	Files             []Attachment
	Headers           map[string]string
}

// SendMessage delivers one message.
func (m *Mailer) SendMessage(ctx context.Context, in Message) error {
	to, subject, body, files := in.To, in.Subject, in.Body, in.Files
	if !m.Configured() {
		return ErrNotConfigured
	}
	from, err := mail.ParseAddress(m.settings.Get("EMAIL_FROM"))
	if err != nil {
		return errors.New("the From address is not a valid email address")
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return errors.New("the recipient address is not valid")
	}
	host := m.settings.Get("SMTP_HOST")
	port := m.settings.Get("SMTP_PORT")
	if port == "" {
		port = "587"
	}

	msg := buildMessage(from, rcpt, subject, body, files, in.Headers)

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	addr := net.JoinHostPort(host, port)
	var conn net.Conn
	if port == "465" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect to the mail server: %w", err)
	}
	defer func() { _ = conn.Close() }()
	// Attachments take longer to upload than a plain message.
	_ = conn.SetDeadline(time.Now().Add(m.timeout + time.Duration(len(msg)>>20)*5*time.Second))

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("mail server greeting: %w", err)
	}
	defer func() { _ = c.Close() }()

	if port != "465" {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("start TLS: %w", err)
			}
		}
	}
	if user := m.settings.Get("SMTP_USERNAME"); user != "" {
		// PlainAuth refuses to send the password over an unencrypted link
		// unless the server is localhost.
		if err := c.Auth(smtp.PlainAuth("", user, m.settings.Get("SMTP_PASSWORD"), host)); err != nil {
			return fmt.Errorf("sign in to the mail server: %w", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return fmt.Errorf("sender rejected: %w", err)
	}
	if err := c.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("recipient rejected: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func buildMessage(from, to *mail.Address, subject, body string, files []Attachment, headers map[string]string) []byte {
	// Subject and addresses come from admin input: strip anything that could
	// start a new header.
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	var b strings.Builder
	b.WriteString("From: " + from.String() + "\r\n")
	b.WriteString("To: " + to.String() + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		// Names are fixed by the caller; values must not start another header.
		b.WriteString(name + ": " + strings.NewReplacer("\r", "", "\n", "").Replace(headers[name]) + "\r\n")
	}
	if len(files) == 0 {
		b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
		b.WriteString(body)
		return []byte(b.String())
	}

	var parts bytes.Buffer
	w := multipart.NewWriter(&parts)
	b.WriteString("Content-Type: multipart/mixed; boundary=" + w.Boundary() + "\r\n\r\n")
	text, _ := w.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=UTF-8"},
		"Content-Transfer-Encoding": {"8bit"},
	})
	_, _ = text.Write([]byte(body))
	for _, f := range files {
		name := strings.NewReplacer("\r", "", "\n", "", `"`, "").Replace(f.Filename)
		part, _ := w.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {mime.FormatMediaType(f.ContentType, map[string]string{"name": name})},
			"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": name})},
			"Content-Transfer-Encoding": {"base64"},
		})
		enc := base64.StdEncoding.EncodeToString(f.Data)
		for len(enc) > 76 {
			_, _ = part.Write([]byte(enc[:76] + "\r\n"))
			enc = enc[76:]
		}
		_, _ = part.Write([]byte(enc + "\r\n"))
	}
	_ = w.Close()
	b.Write(parts.Bytes())
	return []byte(b.String())
}
