package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Error codes for email verification.
const (
	CodeVerifyTokenInvalid    = "VERIFY_TOKEN_INVALID" //nolint:gosec // an error code, not a credential
	CodeVerifyAccountMismatch = "VERIFY_ACCOUNT_MISMATCH"
	CodeEmailNotVerified      = "EMAIL_NOT_VERIFIED"
	CodeEmailTaken            = "EMAIL_TAKEN"
	CodeEmailLocked           = "EMAIL_LOCKED_BY_DEAL"
	CodeRateLimited           = "RATE_LIMITED"
)

const (
	verifyTTL          = 48 * time.Hour
	resendPerMinute    = 1
	resendPerDay       = 5
	resendMinuteWindow = time.Minute
	resendDailyWindow  = 24 * time.Hour
)

var errVerifyTokenInvalid = apierr.New(http.StatusBadRequest, CodeVerifyTokenInvalid,
	"This confirmation link is invalid or has expired. Request a new one.")

var errVerifyAccountMismatch = apierr.New(http.StatusForbidden, CodeVerifyAccountMismatch,
	"Sign in to the account this link was sent to, then confirm again.")

var errEmailNotVerified = apierr.New(http.StatusForbidden, CodeEmailNotVerified,
	"Confirm your email address to do this. We sent you a link when you signed up.")

// requireVerifiedEmail is the one gate for market actions. It returns
// 403 EMAIL_NOT_VERIFIED unless the user's email is confirmed.
func requireVerifiedEmail(ctx context.Context, db repos.DBTX, userID uuid.UUID) error {
	at, found, err := repos.EmailVerifiedAt(ctx, db, userID)
	if err != nil {
		return err
	}
	if !found {
		return apierr.Unauthorized("Account not found.")
	}
	if at == nil {
		return errEmailNotVerified
	}
	// The same gate holds back anyone who hasn't accepted an updated Terms or Privacy Policy.
	return requireCurrentTerms(ctx, db, userID)
}

// issueVerification spends older links and stores a new one for email. It
// returns the raw token to put in the email. Call it inside a transaction.
func (s *AuthService) issueVerification(ctx context.Context, db repos.DBTX, userID uuid.UUID, email string) (string, error) {
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return "", err
	}
	if err := repos.InvalidateEmailVerifications(ctx, db, userID); err != nil {
		return "", err
	}
	if err := repos.CreateEmailVerification(ctx, db, userID, email, hash, time.Now().Add(verifyTTL)); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *AuthService) verifyLink(raw string) string {
	return s.webOrigin + "/verify-email?token=" + url.QueryEscape(raw)
}

// sendVerification emails a confirmation link to user.Email.
func (s *AuthService) sendVerification(ctx context.Context, user models.User, raw string) {
	s.sendAsync(ctx, user, emailtpl.VerifyEmail, map[string]string{"URL": s.verifyLink(raw), "Hours": "48"})
}

// VerifyEmail confirms an address from a link. userID must be the signed-in
// account the link was issued to. A different session is refused and the link
// stays unused, so opening the email cannot verify someone else's account.
func (s *AuthService) VerifyEmail(ctx context.Context, userID uuid.UUID, rawToken string) error {
	if rawToken == "" {
		return errVerifyTokenInvalid
	}
	if userID == uuid.Nil {
		return apierr.Unauthorized("Sign in to confirm this email address.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tok, err := repos.LockEmailVerification(ctx, tx, auth.HashRefreshToken(rawToken))
		if errors.Is(err, repos.ErrNotFound) {
			return errVerifyTokenInvalid
		}
		if err != nil {
			return err
		}
		if tok.UsedAt != nil || time.Now().After(tok.ExpiresAt) {
			return errVerifyTokenInvalid
		}
		// Checked before the link is spent, so the real owner can still use it
		// after signing in to the right account.
		if tok.UserID != userID {
			return errVerifyAccountMismatch
		}
		user, err := repos.LockUser(ctx, tx, tok.UserID)
		if err != nil {
			return err
		}
		// A link for an address the account no longer has proves nothing.
		if !strings.EqualFold(user.Email, tok.Email) {
			return errVerifyTokenInvalid
		}
		if err := repos.InvalidateEmailVerifications(ctx, tx, user.ID); err != nil {
			return err
		}
		return repos.MarkEmailVerified(ctx, tx, user.ID)
	})
}

// WithoutEmailVerification counts every address as confirmed, so market
// actions work without a mail server. Local development only: config refuses
// it in production.
func (s *AuthService) WithoutEmailVerification() *AuthService {
	s.skipVerification = true
	return s
}

// VerifyAllEmails confirms accounts created before verification was skipped.
// It does nothing unless WithoutEmailVerification was set.
func (s *AuthService) VerifyAllEmails(ctx context.Context) error {
	if !s.skipVerification {
		return nil
	}
	return repos.MarkAllEmailsVerified(ctx, s.pool)
}

// startVerification begins confirming a new address. It returns the token to
// email, or confirms the address at once (and returns the updated user) when
// verification is skipped.
func (s *AuthService) startVerification(ctx context.Context, tx pgx.Tx, user models.User) (string, models.User, error) {
	if !s.skipVerification {
		token, err := s.issueVerification(ctx, tx, user.ID, user.Email)
		return token, user, err
	}
	if err := repos.MarkEmailVerified(ctx, tx, user.ID); err != nil {
		return "", user, err
	}
	user, err := repos.GetUserByID(ctx, tx, user.ID)
	return "", user, err
}

// ResendVerification sends a fresh link: at most one a minute and five a day.
// It does nothing for an account that is already verified.
func (s *AuthService) ResendVerification(ctx context.Context, userID uuid.UUID) error {
	var user models.User
	var raw string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		user, err = repos.LockUser(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Account not found.")
		}
		if err != nil {
			return err
		}
		if user.EmailVerified {
			raw = ""
			return nil
		}
		now := time.Now()
		lastMinute, err := repos.CountEmailVerificationsSince(ctx, tx, userID, now.Add(-resendMinuteWindow))
		if err != nil {
			return err
		}
		if lastMinute >= resendPerMinute {
			return apierr.New(http.StatusTooManyRequests, CodeRateLimited, "Wait a minute before asking for another email.")
		}
		today, err := repos.CountEmailVerificationsSince(ctx, tx, userID, now.Add(-resendDailyWindow))
		if err != nil {
			return err
		}
		if today >= resendPerDay {
			return apierr.New(http.StatusTooManyRequests, CodeRateLimited, "You've asked for too many emails today. Try again tomorrow.")
		}
		raw, err = s.issueVerification(ctx, tx, userID, user.Email)
		return err
	})
	if err != nil {
		return err
	}
	if raw != "" {
		s.sendVerification(ctx, user, raw)
	}
	return nil
}

// ChangeEmail switches the account to a new address. It needs a fresh second
// factor when two-factor is on and the current password, clears verification, sends a link to the new address and a notice
// to the old one. It returns the updated user. A same-address call is a no-op.
func (s *AuthService) ChangeEmail(ctx context.Context, userID uuid.UUID, newEmail, currentPassword string) (models.User, error) {
	newEmail = normalizeEmail(newEmail)
	if err := validEmail(newEmail); err != nil {
		return models.User{}, err
	}
	// The code and the password are checked before the transaction, and only when
	// the address changes: every profile save names it, so an ordinary one must
	// neither need a fresh code nor count as a password attempt.
	current, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.Unauthorized("Account not found.")
	}
	if err != nil {
		return models.User{}, err
	}
	if strings.EqualFold(current.Email, newEmail) {
		return current, nil
	}
	if err := requireStepUp(ctx, s.pool, userID, noAmount); err != nil {
		return models.User{}, err
	}
	if err := s.checkCurrentPassword(ctx, userID, currentPassword, current.PasswordHash, "Current password is incorrect."); err != nil {
		return models.User{}, err
	}
	var old, updated models.User
	var raw string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		old, err = repos.LockUser(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Account not found.")
		}
		if err != nil {
			return err
		}
		if strings.EqualFold(old.Email, newEmail) {
			updated = old
			return nil
		}
		if old.PasswordHash != current.PasswordHash {
			return apierr.Conflict("Your password was just changed. Try again with the new one.")
		}
		locked, err := repos.UserInEscrowDeal(ctx, tx, userID)
		if err != nil {
			return err
		}
		if locked {
			return apierr.New(http.StatusConflict, CodeEmailLocked,
				"You can't change your email while a deal is in escrow. Escrow.com already has this address.")
		}
		if err := repos.SetUserEmail(ctx, tx, userID, newEmail); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.New(http.StatusConflict, CodeEmailTaken, "An account with that email already exists.")
			}
			return err
		}
		// A bounce belonged to the old address. The new one is suppressed only
		// when that address already is (a newsletter signup).
		if err := repos.SyncUserSuppression(ctx, tx, userID, newEmail); err != nil {
			return err
		}
		changed, err := repos.GetUserByID(ctx, tx, userID)
		if err != nil {
			return err
		}
		raw, updated, err = s.startVerification(ctx, tx, changed)
		return err
	})
	if err != nil {
		return models.User{}, err
	}
	if !strings.EqualFold(old.Email, updated.Email) {
		if raw != "" {
			s.sendVerification(ctx, updated, raw)
		}
		s.sendAsync(ctx, old, emailtpl.EmailChanged, map[string]string{"NewEmail": newEmail})
	}
	return updated, nil
}
