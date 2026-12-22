package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// CodeResetTokenInvalid is returned when a reset link is unknown, expired or used.
const CodeResetTokenInvalid = "RESET_TOKEN_INVALID" //nolint:gosec // an error code, not a credential

const defaultResetTTLMinutes = 60

var errResetTokenInvalid = apierr.New(http.StatusBadRequest, CodeResetTokenInvalid,
	"This reset link is invalid or has expired. Request a new one.")

func (s *AuthService) resetTTL(ctx context.Context) time.Duration {
	var minutes int
	if err := repos.GetSetting(ctx, s.pool, "password_reset_ttl_minutes", &minutes); err != nil || minutes <= 0 {
		return defaultResetTTLMinutes * time.Minute
	}
	return time.Duration(minutes) * time.Minute
}

// RequestPasswordReset emails a reset link when the account exists and is not
// suspended. It returns nil in every case a caller could observe, so the
// response never reveals whether an email is registered. ip is stored for
// the audit trail only.
func (s *AuthService) RequestPasswordReset(ctx context.Context, email, ip string) error {
	email = normalizeEmail(email)
	user, err := repos.GetUserByEmail(ctx, s.pool, email)
	// Always generate and hash a token so the unknown-account path does the
	// same work as the real one.
	raw, hash, tokErr := auth.NewRefreshToken()
	if tokErr != nil {
		return tokErr
	}
	if errors.Is(err, repos.ErrNotFound) || (err == nil && user.SuspendedAt != nil) {
		return nil
	}
	if err != nil {
		return err
	}

	ttl := s.resetTTL(ctx)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the user so two simultaneous requests leave exactly one live link.
		if _, err := repos.LockUser(ctx, tx, user.ID); err != nil {
			return err
		}
		if err := repos.InvalidatePasswordResets(ctx, tx, user.ID); err != nil {
			return err
		}
		return repos.CreatePasswordReset(ctx, tx, user.ID, hash, time.Now().Add(ttl), ip)
	})
	if err != nil {
		return err
	}
	link := s.webOrigin + "/reset-password?token=" + url.QueryEscape(raw)
	s.sendAsync(ctx, user, emailtpl.PasswordReset, map[string]string{
		"URL": link, "Minutes": strconv.Itoa(int(ttl / time.Minute)),
	})
	return nil
}

// ConfirmPasswordReset sets a new password from a reset link, revokes every
// session, turns off two-factor, and spends the link. It does not sign the
// person in. Clearing MFA matters when someone else enrolled it: the reset
// link proves control of the inbox, and the old authenticator must not lock
// the owner out.
func (s *AuthService) ConfirmPasswordReset(ctx context.Context, rawToken, password string) error {
	if n := utf8.RuneCountInString(password); n < minPasswordLen || n > maxPasswordLen {
		return apierr.Validation(fmt.Sprintf("Password must be between %d and %d characters.", minPasswordLen, maxPasswordLen))
	}
	if rawToken == "" {
		return errResetTokenInvalid
	}
	if err := s.checkPasswordBreach(ctx, password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	var user models.User
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tok, err := repos.LockPasswordReset(ctx, tx, auth.HashRefreshToken(rawToken))
		if errors.Is(err, repos.ErrNotFound) {
			return errResetTokenInvalid
		}
		if err != nil {
			return err
		}
		if tok.UsedAt != nil || time.Now().After(tok.ExpiresAt) {
			return errResetTokenInvalid
		}
		user, err = repos.LockUser(ctx, tx, tok.UserID)
		if err != nil {
			return err
		}
		if user.SuspendedAt != nil {
			return errResetTokenInvalid
		}
		if err := repos.UpdatePasswordHash(ctx, tx, user.ID, hash); err != nil {
			return err
		}
		if err := repos.InvalidatePasswordResets(ctx, tx, user.ID); err != nil {
			return err
		}
		if err := repos.RevokeAllRefreshTokens(ctx, tx, user.ID); err != nil {
			return err
		}
		// Whoever had the account may have registered a phone: it goes too.
		if err := repos.DeleteUserPushDevices(ctx, tx, user.ID); err != nil {
			return err
		}
		cleared, err := clearMFA(ctx, tx, user.ID)
		if err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, user.ID, "password_reset", "user", user.ID, nil); err != nil {
			return err
		}
		if !cleared {
			return nil
		}
		return repos.AddAudit(ctx, tx, user.ID, "mfa.cleared_on_password_reset", "user", user.ID, nil)
	})
	if err != nil {
		return err
	}
	s.sendAsync(ctx, user, emailtpl.PasswordChanged, nil)
	return nil
}

// clearMFA deletes a pending or enabled authenticator and its recovery codes.
// It reports whether anything was stored. Call it inside the reset transaction,
// after the user row is locked.
func clearMFA(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (bool, error) {
	_, err := repos.LockMFA(ctx, tx, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := repos.DeleteMFA(ctx, tx, userID); err != nil {
		return false, err
	}
	return true, nil
}

// sendAsync emails a user in the background, after the state change has
// committed. A failure is logged and never reaches the caller, and sending in
// the background keeps response timing the same whether or not mail is sent.
func (s *AuthService) sendAsync(ctx context.Context, user models.User, key string, extra map[string]string) {
	if s.mailer == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	data := map[string]string{"Name": user.DisplayName, "Email": user.Email}
	for k, v := range extra {
		data[k] = v
	}
	s.mailWG.Add(1)
	safego.Go(ctx, "auth email", func() {
		defer s.mailWG.Done()
		if skip, err := skipSuppressed(ctx, s.pool, user.Email, key); err != nil {
			metrics.Fail(ctx, fmt.Errorf("auth email %s: %w", key, err))
			slog.ErrorContext(ctx, "auth email failed", "template", key, "user_id", user.ID, "err", err)
			return
		} else if skip {
			logSkippedSuppressed(ctx, key, user.ID)
			return
		}
		subject, body, err := renderEmail(ctx, s.pool, key, data)
		if err == nil {
			err = s.mailer.Send(ctx, user.Email, subject, body)
		}
		if err != nil {
			metrics.Fail(ctx, fmt.Errorf("auth email %s: %w", key, err))
			slog.ErrorContext(ctx, "auth email failed", "template", key, "user_id", user.ID, "err", err)
		}
	})
}
