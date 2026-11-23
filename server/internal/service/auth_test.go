package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/auth"
	"github.com/sellbility/sellbility/server/internal/db"
	"github.com/sellbility/sellbility/server/internal/migrate"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/migrations"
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

	// Reusing the old token revokes the whole family, including the rotated one.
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
	if _, err := svc.Refresh(ctx, sess.RefreshToken); err != nil {
		t.Fatalf("kept session should still refresh: %v", err)
	}
	if _, err := svc.Refresh(ctx, other.RefreshToken); err == nil {
		t.Fatal("other session should be revoked")
	} else {
		wantCode(t, err, "UNAUTHORIZED")
	}
	if _, err := svc.Login(ctx, email, "a-long-password"); err == nil {
		t.Fatal("old password should fail")
	}
	if _, err := svc.Login(ctx, email, "another-long-pw"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}
