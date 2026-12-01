package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/resend"
)

func TestRecoveryTemplatesAreNotSuppressed(t *testing.T) {
	for _, key := range []string{emailtpl.PasswordReset, emailtpl.VerifyEmail, emailtpl.AccountSuspended} {
		skip, err := skipSuppressed(context.Background(), nil, "a@b.test", key)
		if err != nil || skip {
			t.Fatalf("%s: skip=%v err=%v", key, skip, err)
		}
	}
}

func TestHardBounceSuppressesAndSkipsOutbox(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	user := newUser(t, pool, "Bounced")
	other := newUser(t, pool, "Soft")
	admin := newUser(t, pool, "Admin")
	cleanupUsers(t, pool, user, other, admin)
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)

	var email, otherEmail string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, user).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, other).Scan(&otherEmail); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO newsletter_subscribers (email, confirmed_at) VALUES ($1, now())`, email); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM newsletter_subscribers WHERE email = $1`, email)
		_, _ = pool.Exec(ctx, `DELETE FROM email_suppression_events WHERE event_id = ANY($1)`,
			[]string{"msg_hard", "msg_soft", "msg_complaint", "msg_signed"})
		_, _ = pool.Exec(ctx, `DELETE FROM audit_log WHERE entity_id = ANY($1)`,
			[]string{user.String(), other.String(), admin.String()})
	})

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return enqueue(ctx, tx, notice{userID: user, key: emailtpl.NDADeclined, dedupe: "suppression-" + user.String(), path: "/x",
			data: map[string]string{"Listing": "L", "Seller": "S"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	secretRaw := bytesRepeat(24)
	secret := "whsec_" + base64.StdEncoding.EncodeToString(secretRaw)
	svc := NewEmailSuppressionService(pool, mapSettings{"RESEND_WEBHOOK_SECRET": secret}, false)
	body := []byte(`{"type":"email.bounced","data":{"to":["Alex <` + email + `>"],"bounce":{"type":"Permanent","message":"550 ` + email + ` unknown"}}}`)
	headers := signResend("msg_hard", body, secretRaw)
	if err := svc.HandleWebhook(ctx, body, headers); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(ctx, body, headers); err != nil {
		t.Fatal(err)
	}

	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'email.suppressed' AND entity = 'user' AND entity_id = $1`, user.String()).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audits = %d, %v", audits, err)
	}
	var events int
	var summary string
	if err := pool.QueryRow(ctx, `SELECT count(*), max(summary) FROM email_suppression_events WHERE event_id = 'msg_hard'`).Scan(&events, &summary); err != nil {
		t.Fatal(err)
	}
	if events != 1 || strings.Contains(summary, "@") || !strings.Contains(summary, "[redacted]") {
		t.Fatalf("events=%d summary=%q", events, summary)
	}
	var reason string
	var suppressed bool
	if err := pool.QueryRow(ctx, `SELECT email_suppressed_at IS NOT NULL, email_suppressed_reason FROM users WHERE id = $1`, user).Scan(&suppressed, &reason); err != nil || !suppressed || reason != resend.ReasonHardBounce {
		t.Fatalf("user suppressed=%v reason=%q err=%v", suppressed, reason, err)
	}
	var subReason string
	if err := pool.QueryRow(ctx, `SELECT suppressed_reason FROM newsletter_subscribers WHERE email = $1`, email).Scan(&subReason); err != nil || subReason != resend.ReasonHardBounce {
		t.Fatalf("subscriber reason=%q err=%v", subReason, err)
	}

	smtp := mailertest.Start(t)
	notes := NewNotificationService(pool, nil, mailer.New(mapSettings{
		"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com",
	}), "https://productexit.test", "test-secret")
	// The webhook already skipped the queued row. Put it back so the sender's
	// own check is what stops SMTP.
	exec(t, pool, `UPDATE email_outbox SET status = 'pending', last_error = '', send_after = now() WHERE user_id = $1`, user)
	if n, err := notes.sendDueTo(ctx, []uuid.UUID{user}); err != nil || n != 0 {
		t.Fatalf("sent %d, %v; suppressed mail must not go out", n, err)
	}
	var status, last string
	if err := pool.QueryRow(ctx, `SELECT status, last_error FROM email_outbox WHERE user_id = $1`, user).Scan(&status, &last); err != nil {
		t.Fatal(err)
	}
	if status != repos.OutboxSkipped || !strings.Contains(last, "suppressed") {
		t.Fatalf("outbox = %s %q", status, last)
	}
	if len(smtp.Messages()) != 0 {
		t.Fatalf("SMTP received %d messages", len(smtp.Messages()))
	}

	soft := []byte(`{"type":"email.bounced","data":{"to":["` + otherEmail + `"],"bounce":{"type":"Transient","message":"mailbox full"}}}`)
	if err := svc.HandleWebhook(ctx, soft, signResend("msg_soft", soft, secretRaw)); err != nil {
		t.Fatal(err)
	}
	var otherOn bool
	if err := pool.QueryRow(ctx, `SELECT email_suppressed_at IS NOT NULL FROM users WHERE id = $1`, other).Scan(&otherOn); err != nil || otherOn {
		t.Fatalf("soft bounce suppressed the address: %v %v", otherOn, err)
	}

	complaint := []byte(`{"type":"email.complained","data":{"to":["` + email + `"]}}`)
	if err := svc.HandleWebhook(ctx, complaint, signResend("msg_complaint", complaint, secretRaw)); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT email_suppressed_reason FROM users WHERE id = $1`, user).Scan(&reason); err != nil || reason != resend.ReasonComplaint {
		t.Fatalf("reason after complaint = %q, %v", reason, err)
	}

	unsigned := NewEmailSuppressionService(pool, mapSettings{}, false)
	if err := unsigned.HandleWebhook(ctx, body, resend.Headers{ID: "msg_open"}); err == nil {
		t.Fatal("production accepted an unsigned webhook")
	}
	bad := signResend("msg_signed", body, secretRaw)
	bad.Signature = "v1,AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	if err := svc.HandleWebhook(ctx, body, bad); err == nil {
		t.Fatal("bad signature accepted")
	}

	adminSvc := NewAdminService(pool)
	detail, err := adminSvc.ClearEmailSuppression(ctx, admin, user)
	if err != nil {
		t.Fatal(err)
	}
	if detail.EmailSuppressedAt != nil || detail.EmailSuppressedReason != nil {
		t.Fatalf("still suppressed: %+v", detail.EmailSuppressedAt)
	}
	var subOn bool
	if err := pool.QueryRow(ctx, `SELECT suppressed_at IS NOT NULL FROM newsletter_subscribers WHERE email = $1`, email).Scan(&subOn); err != nil || subOn {
		t.Fatalf("subscriber still suppressed: %v %v", subOn, err)
	}
	if _, err := adminSvc.ClearEmailSuppression(ctx, admin, user); err == nil {
		t.Fatal("clearing twice should conflict")
	}

	// Suppress again, then confirm recovery mail still sends and other auth mail does not.
	if err := svc.HandleWebhook(ctx, body, signResend("msg_signed", body, secretRaw)); err != nil {
		t.Fatal(err)
	}
	authSvc, err := NewAuthService(pool, auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	authSvc.WithMailer(mailer.New(mapSettings{
		"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com",
	}), "https://productexit.test")
	account, err := repos.GetUserByID(ctx, pool, user)
	if err != nil {
		t.Fatal(err)
	}
	before := len(smtp.Messages())
	authSvc.sendAsync(ctx, account, emailtpl.PasswordChanged, nil)
	authSvc.mailWG.Wait()
	if len(smtp.Messages()) != before {
		t.Fatal("password-changed email was sent to a suppressed address")
	}
	authSvc.sendAsync(ctx, account, emailtpl.PasswordReset, map[string]string{"URL": "https://productexit.test/reset", "Minutes": "60"})
	authSvc.mailWG.Wait()
	if len(smtp.Messages()) != before+1 {
		t.Fatalf("password reset messages = %d, want %d", len(smtp.Messages()), before+1)
	}
}

func signResend(id string, body, key []byte) resend.Headers {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	return resend.Headers{ID: id, Timestamp: ts, Signature: "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))}
}

func bytesRepeat(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = 0x11
	}
	return b
}
