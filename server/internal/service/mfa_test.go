package service

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/migrations"
)

// testSealer stands in for integrations.Store: reversible, so tests can read the secret back.
type testSealer struct{}

func (testSealer) Seal(p string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(p)), nil
}
func (testSealer) Open(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	return string(b), err
}

func newTestMFA(t *testing.T) (*MFAService, *AuthService) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || testing.Short() {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	authSvc, err := NewAuthService(pool, auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return NewMFAService(pool, authSvc, testSealer{}), authSvc
}

// codeAt returns the authenticator code for a moment, from the enrolled secret.
func codeAt(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	c, err := totp.GenerateCode(secret, at)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMFAEnrolLoginAndReplay(t *testing.T) {
	mfa, authSvc := newTestMFA(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "mfa-"+uuid.NewString()+"@example.com", "a-long-password", "Mfa Person")
	if err != nil {
		t.Fatal(err)
	}
	userID := sess.User.ID
	t.Cleanup(func() { cleanupMFAUser(t, mfa, userID) })
	markEmailVerified(t, mfa, userID)

	// Use a controllable clock so the test can move between 30-second steps.
	base := time.Now().Truncate(30 * time.Second).Add(-10 * time.Minute)
	clock := base
	mfa.now = func() time.Time { return clock }

	setup, err := mfa.StartSetup(ctx, userID, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(setup.OtpauthURL, "otpauth://totp/") || !strings.Contains(setup.OtpauthURL, "issuer=Product%20Exit") {
		t.Fatalf("otpauth url = %q", setup.OtpauthURL)
	}

	// A wrong code doesn't enable anything.
	if _, err := mfa.ConfirmSetup(ctx, userID, "000000"); err == nil {
		t.Fatal("wrong code confirmed setup")
	}
	codes, err := mfa.ConfirmSetup(ctx, userID, codeAt(t, setup.Secret, clock))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != recoveryCodeCount {
		t.Fatalf("got %d recovery codes, want %d", len(codes), recoveryCodeCount)
	}
	status, err := mfa.Status(ctx, userID)
	if err != nil || !status.Enabled || status.RecoveryCodesLeft != recoveryCodeCount {
		t.Fatalf("status = %+v, err %v", status, err)
	}

	// Setup can't be restarted once two-factor is on.
	if _, err := mfa.StartSetup(ctx, userID, "a-long-password"); err == nil {
		t.Fatal("StartSetup succeeded on an enabled account")
	}

	// Login now stops at the challenge: no session, only a challenge token.
	clock = clock.Add(30 * time.Second)
	login, err := authSvc.LoginFrom(ctx, sess.User.Email, "a-long-password", LoginMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if !login.MFARequired || login.AccessToken != "" || login.RefreshToken != "" || login.MFAToken == "" {
		t.Fatalf("login should need a second factor, got %+v", login)
	}
	// The challenge token is not an access token.
	if _, err := authSvc.signer.Verify(login.MFAToken); err == nil {
		t.Fatal("challenge token accepted as an access token")
	}

	// A wrong code is refused.
	if _, err := mfa.CompleteLogin(ctx, login.MFAToken, "000000", ""); err == nil {
		t.Fatal("wrong code accepted at login")
	}
	// The right code signs in.
	clock = clock.Add(30 * time.Second)
	done, err := mfa.CompleteLogin(ctx, login.MFAToken, codeAt(t, setup.Secret, clock), "")
	if err != nil {
		t.Fatal(err)
	}
	if done.AccessToken == "" || done.RefreshToken == "" {
		t.Fatal("completed login issued no session")
	}
	// The same code can't be used again (replay).
	login2, _ := authSvc.LoginFrom(ctx, sess.User.Email, "a-long-password", LoginMeta{})
	if _, err := mfa.CompleteLogin(ctx, login2.MFAToken, codeAt(t, setup.Secret, clock), ""); err == nil {
		t.Fatal("a used TOTP step was accepted again")
	}

	// A recovery code signs in once.
	clock = clock.Add(30 * time.Second)
	login3, _ := authSvc.LoginFrom(ctx, sess.User.Email, "a-long-password", LoginMeta{})
	if _, err := mfa.CompleteLogin(ctx, login3.MFAToken, "", strings.ToLower(codes[0])); err != nil {
		t.Fatalf("recovery code refused: %v", err)
	}
	login4, _ := authSvc.LoginFrom(ctx, sess.User.Email, "a-long-password", LoginMeta{})
	if _, err := mfa.CompleteLogin(ctx, login4.MFAToken, "", codes[0]); err == nil {
		t.Fatal("recovery code worked twice")
	}
	status, _ = mfa.Status(ctx, userID)
	if status.RecoveryCodesLeft != recoveryCodeCount-1 {
		t.Fatalf("recovery codes left = %d, want %d", status.RecoveryCodesLeft, recoveryCodeCount-1)
	}

	// Turning it off needs a fresh code too.
	clock = clock.Add(30 * time.Second)
	if err := mfa.Disable(ctx, userID, codeAt(t, setup.Secret, clock), ""); err != nil {
		t.Fatal(err)
	}
	status, _ = mfa.Status(ctx, userID)
	if status.Enabled {
		t.Fatal("still enabled after disable")
	}
	// Login is a plain session again.
	plain, err := authSvc.LoginFrom(ctx, sess.User.Email, "a-long-password", LoginMeta{})
	if err != nil || plain.MFARequired || plain.AccessToken == "" {
		t.Fatalf("login after disable = %+v, err %v", plain, err)
	}
}

func TestMFAStepUpAndThreshold(t *testing.T) {
	mfa, authSvc := newTestMFA(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "stepup-"+uuid.NewString()+"@example.com", "a-long-password", "Step Up")
	if err != nil {
		t.Fatal(err)
	}
	userID := sess.User.ID
	t.Cleanup(func() { cleanupMFAUser(t, mfa, userID) })
	markEmailVerified(t, mfa, userID)

	// Without two-factor, nothing is gated, unless a deal is over the threshold.
	if err := requireStepUp(ctx, mfa.pool, userID, noAmount); err != nil {
		t.Fatalf("no two-factor, no amount: %v", err)
	}
	setThreshold(t, mfa, 100_000)
	defer setThreshold(t, mfa, 0)
	if err := requireStepUp(ctx, mfa.pool, userID, moneyIn(99_999, "USD")); err != nil {
		t.Fatalf("below threshold: %v", err)
	}
	wantCode(t, requireStepUp(ctx, mfa.pool, userID, moneyIn(100_000, "USD")), CodeMFARequired)

	// With two-factor on, a stale check fails and a fresh one passes.
	setup, err := mfa.StartSetup(ctx, userID, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now().Truncate(30 * time.Second).Add(-time.Hour)
	mfa.now = func() time.Time { return clock }
	if _, err := mfa.ConfirmSetup(ctx, userID, codeAt(t, setup.Secret, clock)); err != nil {
		t.Fatal(err)
	}
	// Confirming counts as a fresh factor. Age it past the window.
	if _, err := mfa.pool.Exec(ctx, `UPDATE user_mfa SET step_up_at = now() - interval '11 minutes' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, requireStepUp(ctx, mfa.pool, userID, noAmount), CodeMFAStepUp)

	clock = clock.Add(30 * time.Second)
	if err := mfa.VerifyStepUp(ctx, userID, codeAt(t, setup.Secret, clock), ""); err != nil {
		t.Fatal(err)
	}
	if err := requireStepUp(ctx, mfa.pool, userID, noAmount); err != nil {
		t.Fatalf("fresh step-up refused: %v", err)
	}
	// Enabled accounts are checked by the factor, not the threshold, so no MFA_REQUIRED.
	if err := requireStepUp(ctx, mfa.pool, userID, moneyIn(500_000, "USD")); err != nil {
		t.Fatalf("fresh step-up should cover a large deal: %v", err)
	}
}

func TestChallengeTokenRefusedAsAccessToken(t *testing.T) {
	s := auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute)
	id := uuid.New()
	tok, _, _, err := s.SignChallenge(id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(tok); err == nil {
		t.Fatal("Verify accepted a challenge token")
	}
	if _, err := s.VerifyChallenge(tok); err != nil {
		t.Fatalf("VerifyChallenge refused its own token: %v", err)
	}
	access, _, err := s.Sign(id, "x@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyChallenge(access); err == nil {
		t.Fatal("VerifyChallenge accepted an access token")
	}
}

func TestRecoveryCodeFormat(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		c, err := randomRecoveryCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != 11 || c[5] != '-' {
			t.Fatalf("code %q is not XXXXX-XXXXX", c)
		}
		if strings.ContainsAny(c, "01IO") {
			t.Fatalf("code %q has an ambiguous character", c)
		}
		seen[c] = true
	}
	if len(seen) < 50 {
		t.Fatal("recovery codes repeated")
	}
	if got := normalizeRecoveryCode(" abcde-fghij "); got != "ABCDEFGHIJ" {
		t.Fatalf("normalize = %q", got)
	}
}

func markEmailVerified(t *testing.T, mfa *MFAService, userID uuid.UUID) {
	t.Helper()
	if _, err := mfa.pool.Exec(context.Background(), `UPDATE users SET email_verified_at = now() WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
}

func TestMFASetupRequiresVerifiedEmail(t *testing.T) {
	mfa, authSvc := newTestMFA(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "mfa-unverified-"+uuid.NewString()+"@example.com", "a-long-password", "Unverified")
	if err != nil {
		t.Fatal(err)
	}
	userID := sess.User.ID
	t.Cleanup(func() { cleanupMFAUser(t, mfa, userID) })

	_, err = mfa.StartSetup(ctx, userID, "a-long-password")
	wantCode(t, err, CodeEmailNotVerified)
	_, err = mfa.ConfirmSetup(ctx, userID, "123456")
	wantCode(t, err, CodeEmailNotVerified)

	// A secret stored before the address is confirmed still cannot be turned on.
	markEmailVerified(t, mfa, userID)
	setup, err := mfa.StartSetup(ctx, userID, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mfa.pool.Exec(ctx, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	_, err = mfa.ConfirmSetup(ctx, userID, codeAt(t, setup.Secret, time.Now()))
	wantCode(t, err, CodeEmailNotVerified)
	if status, _ := mfa.Status(ctx, userID); status.Enabled {
		t.Fatal("unverified confirm turned two-factor on")
	}
}

func cleanupMFAUser(t *testing.T, mfa *MFAService, userID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	_ = pgx.BeginFunc(ctx, mfa.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM mfa_recovery_codes WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_mfa WHERE user_id = $1`, userID); err != nil {
			return err
		}
		return nil
	})
}

func setThreshold(t *testing.T, mfa *MFAService, cents int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := mfa.pool.Exec(ctx,
		`INSERT INTO platform_settings (key, value) VALUES ('mfa_required_above_cents', to_jsonb($1::bigint))
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, cents); err != nil {
		t.Fatal(err)
	}
}

func TestMFAResetNeedsFreshVerification(t *testing.T) {
	mfa, authSvc := newTestMFA(t)
	ctx := context.Background()
	user, err := authSvc.Signup(ctx, "reset-"+uuid.NewString()+"@example.com", "a-long-password", "Reset Person")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := authSvc.Signup(ctx, "reset-admin-"+uuid.NewString()+"@example.com", "a-long-password", "Admin")
	if err != nil {
		t.Fatal(err)
	}
	userID := user.User.ID
	t.Cleanup(func() { cleanupMFAUser(t, mfa, userID) })
	markEmailVerified(t, mfa, userID)
	setup, err := mfa.StartSetup(ctx, userID, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now().Truncate(30 * time.Second).Add(-time.Hour)
	mfa.now = func() time.Time { return clock }
	if _, err := mfa.ConfirmSetup(ctx, userID, codeAt(t, setup.Secret, clock)); err != nil {
		t.Fatal(err)
	}
	oldSession, newSession := "vs_old_"+uuid.NewString(), "vs_new_"+uuid.NewString()
	if _, err := mfa.pool.Exec(ctx, `UPDATE users SET kyc_status = 'verified', stripe_identity_session_id = $2 WHERE id = $1`, userID, oldSession); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = mfa.pool.Exec(context.Background(), `DELETE FROM mfa_reset_requests WHERE user_id = $1`, userID)
	})

	if err := mfa.ResetForUser(ctx, admin.User.ID, userID); err != nil {
		t.Fatal(err)
	}
	// Still on: nothing happens until the owner verifies again.
	if status, _ := mfa.Status(ctx, userID); !status.Enabled {
		t.Fatal("reset applied before a new verification")
	}
	if err := mfa.ResetForUser(ctx, admin.User.ID, userID); !containsCode(err, "CONFLICT") {
		t.Fatalf("second reset while pending: %v", err)
	}
	// The same session on file doesn't count.
	err = pgx.BeginFunc(ctx, mfa.pool, func(tx pgx.Tx) error { return mfa.completeResetIfFresh(ctx, tx, userID, oldSession) })
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := mfa.Status(ctx, userID); !status.Enabled {
		t.Fatal("the session on file completed the reset")
	}
	// A new verified session does.
	err = pgx.BeginFunc(ctx, mfa.pool, func(tx pgx.Tx) error { return mfa.completeResetIfFresh(ctx, tx, userID, newSession) })
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := mfa.Status(ctx, userID); status.Enabled {
		t.Fatal("a fresh verification didn't complete the reset")
	}
}
