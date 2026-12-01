// Package mailer sends plain-text email over SMTP. Settings are read on every
// send, so an admin's change applies without a restart.
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotConfigured means no SMTP host or From address is set.
var ErrNotConfigured = errors.New("email is not configured: set the SMTP host and From address")

// ErrTLSRequired means the mail server does not offer STARTTLS while
// SMTP_REQUIRE_TLS is on, so nothing was sent.
var ErrTLSRequired = errors.New("the mail server does not offer STARTTLS and SMTP_REQUIRE_TLS is on: refusing to send in clear text")

// Settings reads configuration values by name.
type Settings interface{ Get(key string) string }

// Mailer sends email.
type Mailer struct {
	settings Settings
	timeout  time.Duration
	rootCAs  *x509.CertPool // nil uses the system roots; set by tests

	mu   sync.Mutex // guards sess and serialises sends
	sess *session   // kept connection, reused across sends
}

// WithRootCAs makes the mailer trust pool when it verifies the server's
// certificate. It exists for tests that run a server with a private CA.
func (m *Mailer) WithRootCAs(pool *x509.CertPool) *Mailer {
	m.rootCAs = pool
	return m
}

// requireTLS reports whether mail must never travel in clear text.
// SMTP_REQUIRE_TLS wins when set; otherwise it is on in production.
func (m *Mailer) requireTLS() bool {
	switch strings.ToLower(strings.TrimSpace(m.settings.Get("SMTP_REQUIRE_TLS"))) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return strings.EqualFold(strings.TrimSpace(m.settings.Get("APP_ENV")), "production")
}

func (m *Mailer) tlsConfig(host string) *tls.Config {
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: m.rootCAs}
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
	// HTML, when set, is sent as the text/html alternative to Body. Body stays
	// the text/plain part.
	HTML    string
	Files   []Attachment
	Headers map[string]string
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

	msg := buildMessage(from, rcpt, subject, body, in.HTML, files, in.Headers, host)

	m.mu.Lock()
	defer m.mu.Unlock()
	cfg := connConfig{
		host: host, port: port,
		user: m.settings.Get("SMTP_USERNAME"), pass: m.settings.Get("SMTP_PASSWORD"),
		requireTLS: m.requireTLS(),
	}
	// Attachments take longer to upload than a plain message.
	deadline := m.timeout + time.Duration(len(msg)>>20)*5*time.Second

	err = m.deliver(ctx, cfg, from.Address, rcpt.Address, msg, deadline)
	var retry *staleError
	if errors.As(err, &retry) && retry.reused {
		// The kept connection had gone bad: send once more on a fresh one.
		err = m.deliver(ctx, cfg, from.Address, rcpt.Address, msg, deadline)
	}
	var stale *staleError
	if errors.As(err, &stale) {
		return stale.err
	}
	return err
}

// Close ends the kept SMTP connection, if any. The mailer stays usable: the
// next send opens a new one.
func (m *Mailer) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sess == nil {
		return nil
	}
	s := m.sess
	m.sess = nil
	_ = s.conn.SetDeadline(time.Now().Add(2 * time.Second))
	_ = s.client.Quit()
	return s.client.Close()
}

// idleLimit is how long a connection may sit unused before it is replaced;
// servers commonly drop idle sessions after about a minute.
const idleLimit = 30 * time.Second

type connConfig struct {
	host, port, user, pass string
	requireTLS             bool
}

// session is one authenticated SMTP connection.
type session struct {
	conn     net.Conn
	client   *smtp.Client
	cfg      connConfig
	lastUsed time.Time
}

// staleError marks a failure that says the connection, not the message, was
// the problem and that nothing was accepted, so a fresh connection may retry.
// reused is true when the connection came from a previous send.
type staleError struct {
	err    error
	reused bool
}

func (e *staleError) Error() string { return e.err.Error() }
func (e *staleError) Unwrap() error { return e.err }

// drop closes and forgets the kept connection.
func (m *Mailer) drop() {
	if m.sess != nil {
		_ = m.sess.client.Close()
		m.sess = nil
	}
}

// open returns a ready session: the kept one when it matches the settings and
// still answers NOOP, else a new connection. The caller holds m.mu.
func (m *Mailer) open(ctx context.Context, cfg connConfig, deadline time.Duration) (*session, bool, error) {
	if s := m.sess; s != nil {
		if s.cfg == cfg && time.Since(s.lastUsed) < idleLimit {
			_ = s.conn.SetDeadline(time.Now().Add(m.timeout))
			if s.client.Noop() == nil {
				return s, true, nil
			}
		}
		m.drop()
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	addr := net.JoinHostPort(cfg.host, cfg.port)
	var conn net.Conn
	var err error
	if cfg.port == "465" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, m.tlsConfig(cfg.host))
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, false, fmt.Errorf("connect to the mail server: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(deadline))
	c, err := smtp.NewClient(conn, cfg.host)
	if err != nil {
		_ = conn.Close()
		return nil, false, fmt.Errorf("mail server greeting: %w", err)
	}
	fail := func(err error) (*session, bool, error) { _ = c.Close(); return nil, false, err }
	if cfg.port != "465" {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(m.tlsConfig(cfg.host)); err != nil {
				return fail(fmt.Errorf("start TLS: %w", err))
			}
		} else if cfg.requireTLS {
			// Never fall back to clear text: nothing has been sent yet.
			return fail(ErrTLSRequired)
		}
	}
	if cfg.user != "" {
		// PlainAuth refuses to send the password over an unencrypted link
		// unless the server is localhost.
		if err := c.Auth(smtp.PlainAuth("", cfg.user, cfg.pass, cfg.host)); err != nil {
			return fail(fmt.Errorf("sign in to the mail server: %w", err))
		}
	}
	return &session{conn: conn, client: c, cfg: cfg, lastUsed: time.Now()}, false, nil
}

// isReply reports whether err is the server's answer to a command, which
// means the connection itself still works.
func isReply(err error) bool {
	var te *textproto.Error
	return errors.As(err, &te)
}

// deliver sends one message on the kept connection, opening one if needed.
// The caller holds m.mu. A broken kept connection comes back as a *staleError.
func (m *Mailer) deliver(ctx context.Context, cfg connConfig, from, rcpt string, msg []byte, deadline time.Duration) error {
	s, reused, err := m.open(ctx, cfg, deadline)
	if err != nil {
		return err
	}
	m.sess = s
	_ = s.conn.SetDeadline(time.Now().Add(deadline))
	// broken wraps a pre-DATA failure; a dead kept connection is retried.
	broken := func(err error, what string) error {
		if isReply(err) {
			// The server answered, so the connection works: end the
			// transaction and keep it, unless even that fails.
			if s.client.Reset() != nil {
				m.drop()
			}
			return fmt.Errorf("%s: %w", what, err)
		}
		m.drop()
		return &staleError{err: fmt.Errorf("%s: %w", what, err), reused: reused}
	}
	if err := s.client.Mail(from); err != nil {
		return broken(err, "sender rejected")
	}
	if err := s.client.Rcpt(rcpt); err != nil {
		return broken(err, "recipient rejected")
	}
	w, err := s.client.Data()
	if err != nil {
		if isReply(err) {
			m.drop()
			return err
		}
		m.drop()
		return &staleError{err: err, reused: reused}
	}
	if _, err := w.Write(msg); err != nil {
		m.drop()
		return &staleError{err: err, reused: reused}
	}
	// A failure at the final dot is ambiguous (the server may have the
	// message), so it is reported and never retried.
	if err := w.Close(); err != nil {
		m.drop()
		return err
	}
	s.lastUsed = time.Now()
	return nil
}

func buildMessage(from, to *mail.Address, subject, body, html string, files []Attachment, headers map[string]string, smtpHost string) []byte {
	// Subject and addresses come from admin input: strip anything that could
	// start a new header.
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	var b strings.Builder
	b.WriteString("From: " + from.String() + "\r\n")
	b.WriteString("To: " + to.String() + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: " + newMessageID(from, smtpHost) + "\r\n")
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
	html = strings.ReplaceAll(strings.ReplaceAll(html, "\r\n", "\n"), "\n", "\r\n")
	if len(files) == 0 && html != "" {
		var parts bytes.Buffer
		w := multipart.NewWriter(&parts)
		b.WriteString("Content-Type: multipart/alternative; boundary=" + w.Boundary() + "\r\n\r\n")
		writeAlternatives(w, body, html)
		_ = w.Close()
		b.Write(parts.Bytes())
		return []byte(b.String())
	}
	if len(files) == 0 {
		cte, data := transferEncode(body)
		b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		b.WriteString("Content-Transfer-Encoding: " + cte + "\r\n\r\n")
		b.WriteString(data)
		return []byte(b.String())
	}

	var parts bytes.Buffer
	w := multipart.NewWriter(&parts)
	b.WriteString("Content-Type: multipart/mixed; boundary=" + w.Boundary() + "\r\n\r\n")
	if html != "" {
		var alt bytes.Buffer
		aw := multipart.NewWriter(&alt)
		writeAlternatives(aw, body, html)
		_ = aw.Close()
		p, _ := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=" + aw.Boundary()}})
		_, _ = p.Write(alt.Bytes())
	} else {
		cte, data := transferEncode(body)
		text, _ := w.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {"text/plain; charset=UTF-8"},
			"Content-Transfer-Encoding": {cte},
		})
		_, _ = text.Write([]byte(data))
	}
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

// writeAlternatives writes the text part first and the HTML part last, which
// is the order mail clients prefer (the last one they can show wins).
func writeAlternatives(w *multipart.Writer, text, html string) {
	for _, p := range []struct{ typ, body string }{{"text/plain", text}, {"text/html", html}} {
		cte, data := transferEncode(p.body)
		part, _ := w.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {p.typ + "; charset=UTF-8"},
			"Content-Transfer-Encoding": {cte},
		})
		_, _ = part.Write([]byte(data))
	}
}

// transferEncode sends UTF-8 text as 8bit when every line fits RFC 5322's
// 998-character limit, the same bytes the plain sender always wrote, so raw
// messages stay readable. Longer lines fall back to quoted-printable.
func transferEncode(body string) (string, string) {
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > 998 {
			return "quoted-printable", encodeQP(body)
		}
	}
	return "8bit", body
}

// encodeQP encodes a CRLF body as quoted-printable, which wraps lines at 76
// characters so none can break RFC 5322's 998-character limit.
func encodeQP(body string) string {
	var buf bytes.Buffer
	w := quotedprintable.NewWriter(&buf)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
	return buf.String()
}

// newMessageID returns "<random@domain>" using the From domain, else the SMTP
// host, else localhost. It never contains the recipient's address.
func newMessageID(from *mail.Address, smtpHost string) string {
	domain := ""
	if i := strings.LastIndex(from.Address, "@"); i >= 0 {
		domain = from.Address[i+1:]
	}
	if domain == "" || strings.ContainsAny(domain, " <>\r\n") {
		domain = smtpHost
	}
	if domain == "" || strings.ContainsAny(domain, " <>@\r\n") {
		domain = "localhost"
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	h := hex.EncodeToString(raw[:])
	return "<" + h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:] + "@" + domain + ">"
}
