package service

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
)

var resetTokenRE = regexp.MustCompile(`/reset-password\?token=([A-Za-z0-9_-]+)`)

type resetFixture struct {
	svc   *AuthService
	smtp  *mailertest.Server
	email string
	id    uuid.UUID
}

func newResetFixture(t *testing.T) resetFixture {
	t.Helper()
	svc := newTestAuthService(t)
	store, err := integrations.NewStore(svc.pool, "0123456789abcdef0123456789abcdef", false)
	if err != nil {
		t.Fatal(err)
	}
	smtp := mailertest.Start(t)
	t.Setenv("SMTP_HOST", smtp.Host)
	t.Setenv("SMTP_PORT", smtp.Port)
	t.Setenv("EMAIL_FROM", "Product Exit <no-reply@example.com>")
	// Sign up before the mailer is attached so the signup email does not
	// land in the inbox these tests count.
	email := "reset-" + uuid.NewString() + "@example.com"
	sess, err := svc.Signup(context.Background(), email, "old-long-password", "Rae Reset")
	if err != nil {
		t.Fatal(err)
	}
	svc.WithMailer(mailer.New(store), "https://app.example/")
	return resetFixture{svc: svc, smtp: smtp, email: email, id: sess.User.ID}
}

// token requests a link and returns the raw token from the email just sent.
func (f resetFixture) request(t *testing.T, email string) string {
	t.Helper()
	before := len(f.smtp.Messages())
	if err := f.svc.RequestPasswordReset(context.Background(), email, "203.0.113.9"); err != nil {
		t.Fatalf("request: %v", err)
	}
	f.svc.mailWG.Wait()
	msgs := f.smtp.Messages()
	if len(msgs) == before {
		return ""
	}
	m := resetTokenRE.FindStringSubmatch(msgs[len(msgs)-1])
	if m == nil {
		t.Fatalf("no link in email: %q", msgs[len(msgs)-1])
	}
	return m[1]
}

func TestPasswordResetUnknownEmailSendsNothing(t *testing.T) {
	f := newResetFixture(t)
	if tok := f.request(t, "nobody-"+uuid.NewString()+"@example.com"); tok != "" {
		t.Fatal("email sent for unknown account")
	}
	if n := len(f.smtp.Messages()); n != 0 {
		t.Fatalf("messages = %d", n)
	}
}

func TestPasswordResetSuspendedGetsNoEmail(t *testing.T) {
	f := newResetFixture(t)
	if _, err := f.svc.pool.Exec(context.Background(), `UPDATE users SET suspended_at = now() WHERE id = $1`, f.id); err != nil {
		t.Fatal(err)
	}
	if tok := f.request(t, f.email); tok != "" {
		t.Fatal("email sent to suspended account")
	}
}

func TestPasswordResetFlow(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	sess, err := f.svc.Login(ctx, f.email, "old-long-password")
	if err != nil {
		t.Fatal(err)
	}

	tok := f.request(t, strings.ToUpper(f.email)) // case-insensitive lookup
	if tok == "" {
		t.Fatal("no email for a real account")
	}
	if !strings.Contains(f.smtp.Messages()[0], "60 minutes") {
		t.Fatalf("email lacks the expiry: %q", f.smtp.Messages()[0])
	}
	// Only the hash is stored.
	var stored string
	if err := f.svc.pool.QueryRow(ctx, `SELECT token_hash FROM password_reset_tokens WHERE user_id = $1 AND used_at IS NULL`, f.id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == tok || stored != auth.HashRefreshToken(tok) {
		t.Fatalf("stored token = %q", stored)
	}

	wantCode(t, f.svc.ConfirmPasswordReset(ctx, tok, "short"), "VALIDATION_FAILED")
	wantCode(t, f.svc.ConfirmPasswordReset(ctx, "not-a-token", "new-long-password"), CodeResetTokenInvalid)

	if err := f.svc.ConfirmPasswordReset(ctx, tok, "new-long-password"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	f.svc.mailWG.Wait()
	if msgs := f.smtp.Messages(); len(msgs) != 2 || !strings.Contains(msgs[1], "was just changed") {
		t.Fatalf("expected a password_changed email, got %q", msgs)
	}

	// All sessions are gone, the old password no longer works, the new one does.
	_, err = f.svc.Refresh(ctx, sess.RefreshToken)
	wantCode(t, err, "UNAUTHORIZED")
	_, err = f.svc.Login(ctx, f.email, "old-long-password")
	wantCode(t, err, "UNAUTHORIZED")
	if _, err := f.svc.Login(ctx, f.email, "new-long-password"); err != nil {
		t.Fatalf("login with new password: %v", err)
	}

	// The link is spent.
	wantCode(t, f.svc.ConfirmPasswordReset(ctx, tok, "another-long-password"), CodeResetTokenInvalid)

	var n int
	if err := f.svc.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'password_reset' AND entity_id = $1`, f.id.String()).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
}

func TestPasswordResetExpiredToken(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	tok := f.request(t, f.email)
	if _, err := f.svc.pool.Exec(ctx, `UPDATE password_reset_tokens SET expires_at = $2 WHERE user_id = $1`, f.id, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	wantCode(t, f.svc.ConfirmPasswordReset(ctx, tok, "new-long-password"), CodeResetTokenInvalid)
	if _, err := f.svc.Login(ctx, f.email, "old-long-password"); err != nil {
		t.Fatalf("password changed by an expired link: %v", err)
	}
}

func TestPasswordResetNewRequestInvalidatesOld(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	first := f.request(t, f.email)
	second := f.request(t, f.email)
	if first == second {
		t.Fatal("tokens repeat")
	}
	wantCode(t, f.svc.ConfirmPasswordReset(ctx, first, "new-long-password"), CodeResetTokenInvalid)
	if err := f.svc.ConfirmPasswordReset(ctx, second, "new-long-password"); err != nil {
		t.Fatalf("newest link: %v", err)
	}
}

func TestPasswordResetSuspendedAfterRequest(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	tok := f.request(t, f.email)
	if _, err := f.svc.pool.Exec(ctx, `UPDATE users SET suspended_at = now() WHERE id = $1`, f.id); err != nil {
		t.Fatal(err)
	}
	wantCode(t, f.svc.ConfirmPasswordReset(ctx, tok, "new-long-password"), CodeResetTokenInvalid)
}

// An inbox alone must never get past the second factor.
func TestPasswordResetKeepsMFA(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = f.svc.pool.Exec(context.Background(), `DELETE FROM mfa_recovery_codes WHERE user_id = $1`, f.id)
		_, _ = f.svc.pool.Exec(context.Background(), `DELETE FROM user_mfa WHERE user_id = $1`, f.id)
	})
	rows := func() (mfa, codes int) {
		if err := f.svc.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM user_mfa WHERE user_id = $1),
			(SELECT count(*) FROM mfa_recovery_codes WHERE user_id = $1)`, f.id).Scan(&mfa, &codes); err != nil {
			t.Fatal(err)
		}
		return mfa, codes
	}

	// A setup nobody confirmed is dropped.
	if _, err := f.svc.pool.Exec(ctx, `INSERT INTO user_mfa (user_id, totp_secret_enc) VALUES ($1, 'pending')`, f.id); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ConfirmPasswordReset(ctx, f.request(t, f.email), "new-long-password"); err != nil {
		t.Fatal(err)
	}
	f.svc.mailWG.Wait() // or the "password changed" notice could follow the next link
	if mfa, _ := rows(); mfa != 0 {
		t.Fatal("an unconfirmed setup survived the reset")
	}

	if _, err := f.svc.pool.Exec(ctx,
		`INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at) VALUES ($1, 'sealed-secret', now())`, f.id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.pool.Exec(ctx, `INSERT INTO mfa_recovery_codes (user_id, code_hash) VALUES ($1, 'hash')`, f.id); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ConfirmPasswordReset(ctx, f.request(t, f.email), "newer-long-password"); err != nil {
		t.Fatal(err)
	}
	if mfa, codes := rows(); mfa != 1 || codes != 1 {
		t.Fatalf("mfa rows=%d codes=%d, want both kept", mfa, codes)
	}
	login, err := f.svc.Login(ctx, f.email, "newer-long-password")
	if err != nil || !login.MFARequired || login.AccessToken != "" {
		t.Fatalf("login after reset = %+v, err %v", login, err)
	}
	f.svc.mailWG.Wait()
}

func TestChangePasswordKeepsMFA(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = f.svc.pool.Exec(context.Background(), `DELETE FROM user_mfa WHERE user_id = $1`, f.id)
	})
	if _, err := f.svc.pool.Exec(ctx,
		`INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at, step_up_at) VALUES ($1, 'sealed-secret', now(), now())`, f.id); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ChangePassword(ctx, f.id, "old-long-password", "new-long-password", ""); err != nil {
		t.Fatal(err)
	}
	var n, audits int
	if err := f.svc.pool.QueryRow(ctx, `SELECT count(*) FROM user_mfa WHERE user_id = $1 AND enabled_at IS NOT NULL`, f.id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.pool.QueryRow(ctx,
		`SELECT count(*) FROM audit_log WHERE action = 'mfa.cleared_on_password_reset' AND entity_id = $1`, f.id.String()).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if n != 1 || audits != 0 {
		t.Fatalf("mfa rows=%d cleared audits=%d", n, audits)
	}
	f.svc.mailWG.Wait()
}

func TestChangePasswordSendsNotice(t *testing.T) {
	f := newResetFixture(t)
	if err := f.svc.ChangePassword(context.Background(), f.id, "old-long-password", "new-long-password", ""); err != nil {
		t.Fatal(err)
	}
	f.svc.mailWG.Wait()
	if msgs := f.smtp.Messages(); len(msgs) != 1 || !strings.Contains(msgs[0], "was just changed") {
		t.Fatalf("messages = %q", msgs)
	}
}
