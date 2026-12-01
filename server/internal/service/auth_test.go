package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/migrations"
)

// Integration test: requires TEST_DATABASE_URL (set in CI and `make test`).
func newTestAuthService(t *testing.T) *AuthService {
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
	svc, err := NewAuthService(pool, auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
}

func TestAuthFlow(t *testing.T) {
	svc := newTestAuthService(t)
	ctx := context.Background()
	email := "user-" + uuid.NewString() + "@Example.com"

	sess, err := svc.Signup(ctx, email, "a-long-password", "Seller")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}
	if sess.AccessToken == "" || sess.RefreshToken == "" {
		t.Fatal("expected tokens")
	}

	_, err = svc.Signup(ctx, email, "a-long-password", "Dup")
	wantCode(t, err, "CONFLICT")

	_, err = svc.Login(ctx, email, "wrong-password!")
	wantCode(t, err, "UNAUTHORIZED")

	login, err := svc.Login(ctx, email, "a-long-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	rotated, err := svc.Refresh(ctx, login.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	// Reusing the old token after the grace window revokes the whole family,
	// including the rotated one.
	if _, err := svc.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() - interval '1 minute' WHERE token_hash = $1`,
		auth.HashRefreshToken(login.RefreshToken)); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Refresh(ctx, login.RefreshToken)
	wantCode(t, err, "UNAUTHORIZED")
	_, err = svc.Refresh(ctx, rotated.RefreshToken)
	wantCode(t, err, "UNAUTHORIZED")

	me, err := svc.Me(ctx, sess.User.ID)
	if err != nil || me.DisplayName != "Seller" {
		t.Fatalf("me = %+v, err = %v", me, err)
	}
}

func TestSignupValidation(t *testing.T) {
	svc := &AuthService{}
	_, err := svc.Signup(context.Background(), "not-an-email", "a-long-password", "x")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = svc.Signup(context.Background(), "a@example.com", "short", "x")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = svc.Signup(context.Background(), "a@example.com", "a-long-password", "  ")
	wantCode(t, err, "VALIDATION_FAILED")
}

func TestChangePasswordValidation(t *testing.T) {
	svc := &AuthService{}
	err := svc.ChangePassword(context.Background(), uuid.New(), "current-password", "short", "")
	wantCode(t, err, "VALIDATION_FAILED")
	err = svc.ChangePassword(context.Background(), uuid.New(), "same-password-xx", "same-password-xx", "")
	wantCode(t, err, "VALIDATION_FAILED")
}

func TestAccountSettingsAndPassword(t *testing.T) {
	svc := newTestAuthService(t)
	ctx := context.Background()
	email := "settings-" + uuid.NewString() + "@example.com"

	sess, err := svc.Signup(ctx, email, "a-long-password", "Seller")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}

	got, err := svc.AccountSettings(ctx, sess.User.ID)
	if err != nil || !got.NotifyOffers || !got.NotifyBids || !got.NotifyDeals {
		t.Fatalf("defaults = %+v, err = %v", got, err)
	}
	updated, err := svc.UpdateAccountSettings(ctx, sess.User.ID, models.AccountSettings{
		NotifyOffers: false, NotifyBids: true, NotifyDeals: false,
	})
	if err != nil || updated.NotifyOffers || !updated.NotifyBids || updated.NotifyDeals {
		t.Fatalf("updated = %+v, err = %v", updated, err)
	}

	other, err := svc.Login(ctx, email, "a-long-password")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if err := svc.ChangePassword(ctx, sess.User.ID, "wrong-password!", "another-long-pw", sess.RefreshToken); err == nil {
		t.Fatal("expected the current password to be rejected")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}
	if err := svc.ChangePassword(ctx, sess.User.ID, "a-long-password", "another-long-pw", sess.RefreshToken); err != nil {
		t.Fatalf("change password: %v", err)
	}
	kept, err := svc.Refresh(ctx, sess.RefreshToken)
	if err != nil {
		t.Fatalf("kept session should still refresh: %v", err)
	}
	if _, err := svc.Refresh(ctx, other.RefreshToken); err == nil {
		t.Fatal("other session should be revoked")
	} else {
		wantCode(t, err, "UNAUTHORIZED")
	}
	if _, err := svc.Refresh(ctx, kept.RefreshToken); err != nil {
		t.Fatalf("rejected refresh must not end the kept session: %v", err)
	}
	if _, err := svc.Login(ctx, email, "a-long-password"); err == nil {
		t.Fatal("old password should fail")
	}
	if _, err := svc.Login(ctx, email, "another-long-pw"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}

func TestLoginLockout(t *testing.T) {
	svc := newTestAuthService(t)
	ctx := context.Background()
	email := "lock-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() {
		_, _ = svc.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity = 'login' AND entity_id = $1`, email)
		_, _ = svc.pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})
	if _, err := svc.Signup(ctx, email, "a-long-password", "Seller"); err != nil {
		t.Fatal(err)
	}
	meta := LoginMeta{IP: "203.0.113.7", UserAgent: "test-agent"}
	for i := 0; i < maxFailedLogins; i++ {
		_, err := svc.LoginFrom(ctx, email, "wrong-password!", meta)
		wantCode(t, err, "UNAUTHORIZED")
	}
	// Locked: even the right password gets the generic error.
	_, err := svc.LoginFrom(ctx, email, "a-long-password", meta)
	wantCode(t, err, "UNAUTHORIZED")
	if err.Error() != errInvalidCredentials.Error() {
		t.Fatalf("lockout answer differs from a wrong password: %v", err)
	}

	var failed, locked int
	_ = svc.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE action = 'login_failed'), count(*) FILTER (WHERE action = 'login_locked')
		FROM audit_log WHERE entity = 'login' AND entity_id = $1`, email).Scan(&failed, &locked)
	if failed != maxFailedLogins || locked != 1 {
		t.Fatalf("audit rows: failed=%d locked=%d", failed, locked)
	}
	var data string
	_ = svc.pool.QueryRow(ctx, `SELECT data::text FROM audit_log WHERE action = 'login_failed' AND entity_id = $1 LIMIT 1`, email).Scan(&data)
	if !strings.Contains(data, "203.0.113.7") || strings.Contains(data, "wrong-password") {
		t.Fatalf("audit data = %s", data)
	}

	// Once the window passes, the right password works again.
	if _, err := svc.pool.Exec(ctx, `UPDATE audit_log SET created_at = now() - interval '20 minutes' WHERE entity = 'login' AND entity_id = $1`, email); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoginFrom(ctx, email, "a-long-password", meta); err != nil {
		t.Fatalf("after the lock expires: %v", err)
	}
}

func TestLoginLockoutIsPerIP(t *testing.T) {
	svc := newTestAuthService(t)
	ctx := context.Background()
	email := "lockip-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() {
		_, _ = svc.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity = 'login' AND entity_id = $1`, email)
		_, _ = svc.pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})
	if _, err := svc.Signup(ctx, email, "a-long-password", "Seller"); err != nil {
		t.Fatal(err)
	}
	attacker := LoginMeta{IP: "203.0.113.50", UserAgent: "a"}
	owner := LoginMeta{IP: "198.51.100.9", UserAgent: "b"}
	for i := 0; i < maxFailedLogins; i++ {
		_, err := svc.LoginFrom(ctx, email, "wrong-password!", attacker)
		wantCode(t, err, "UNAUTHORIZED")
	}
	_, err := svc.LoginFrom(ctx, email, "a-long-password", attacker)
	wantCode(t, err, "UNAUTHORIZED")
	if _, err := svc.LoginFrom(ctx, email, "a-long-password", owner); err != nil {
		t.Fatalf("a different address must still sign in: %v", err)
	}
}

func TestLoginLockoutEmailWideBackstop(t *testing.T) {
	svc := newTestAuthService(t)
	ctx := context.Background()
	email := "lockall-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() {
		_, _ = svc.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity = 'login' AND entity_id = $1`, email)
		_, _ = svc.pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})
	if _, err := svc.Signup(ctx, email, "a-long-password", "Seller"); err != nil {
		t.Fatal(err)
	}
	// Few failures per address, many addresses.
	for i := 0; i < maxFailedLoginsAnyIP; i++ {
		meta := LoginMeta{IP: "192.0.2." + strconv.Itoa(i%250+1), UserAgent: "bot"}
		_, err := svc.LoginFrom(ctx, email, "wrong-password!", meta)
		wantCode(t, err, "UNAUTHORIZED")
	}
	_, err := svc.LoginFrom(ctx, email, "a-long-password", LoginMeta{IP: "198.51.100.77"})
	wantCode(t, err, "UNAUTHORIZED")
}
