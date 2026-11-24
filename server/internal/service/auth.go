// Package service contains business logic. Services own transactions and
// return *apierr.Error for expected failures.
package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/auth"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/repos"
)

const (
	minPasswordLen    = 12
	maxPasswordLen    = 256
	maxDisplayNameLen = 80
)

var errInvalidCredentials = apierr.Unauthorized("Invalid email or password.")
var errInvalidSession = apierr.Unauthorized("Your session has expired. Please log in again.")

// CodeAccountSuspended is the error code for a suspended account. The web app
// signs the person out when it sees it.
const CodeAccountSuspended = "ACCOUNT_SUSPENDED"

func suspendedError(u models.User) *apierr.Error {
	msg := "Your account has been suspended."
	if u.SuspensionReason != "" {
		msg += " Reason: " + u.SuspensionReason
	}
	return apierr.New(http.StatusForbidden, CodeAccountSuspended, msg)
}

// EnsureActive fails when the account is missing or suspended. It runs on every
// authenticated request, so a suspension ends a live access token at once.
func (s *AuthService) EnsureActive(ctx context.Context, userID uuid.UUID) error {
	var suspendedAt *time.Time
	var reason string
	err := s.pool.QueryRow(ctx, `SELECT suspended_at, suspension_reason FROM users WHERE id = $1`, userID).Scan(&suspendedAt, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return errInvalidSession
	}
	if err != nil {
		return err
	}
	if suspendedAt != nil {
		return suspendedError(models.User{SuspensionReason: reason})
	}
	return nil
}

// Session is the result of a successful signup, login, or refresh.
type Session struct {
	User             models.User
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// AuthService handles accounts and sessions.
type AuthService struct {
	pool       *pgxpool.Pool
	signer     *auth.Signer
	refreshTTL time.Duration
	dummyHash  string
}

// NewAuthService creates an AuthService.
func NewAuthService(pool *pgxpool.Pool, signer *auth.Signer, refreshTTL time.Duration) (*AuthService, error) {
	// Used to keep login timing constant when the email does not exist.
	dummy, err := auth.HashPassword("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &AuthService{pool: pool, signer: signer, refreshTTL: refreshTTL, dummyHash: dummy}, nil
}

// Signup creates an account and starts a session.
func (s *AuthService) Signup(ctx context.Context, email, password, displayName string) (Session, error) {
	email = normalizeEmail(email)
	displayName = strings.TrimSpace(displayName)

	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, "@") {
		return Session{}, apierr.Validation("Enter a valid email address.")
	}
	if n := utf8.RuneCountInString(password); n < minPasswordLen || n > maxPasswordLen {
		return Session{}, apierr.Validation(fmt.Sprintf("Password must be between %d and %d characters.", minPasswordLen, maxPasswordLen))
	}
	if displayName == "" || utf8.RuneCountInString(displayName) > maxDisplayNameLen {
		return Session{}, apierr.Validation(fmt.Sprintf("Display name is required (max %d characters).", maxDisplayNameLen))
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return Session{}, err
	}

	var sess Session
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, err := repos.CreateUser(ctx, tx, email, hash, displayName)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("An account with that email already exists.")
		}
		if err != nil {
			return err
		}
		sess, err = s.issue(ctx, tx, user)
		return err
	})
	return sess, err
}

// Login verifies credentials and starts a session.
func (s *AuthService) Login(ctx context.Context, email, password string) (Session, error) {
	user, err := repos.GetUserByEmail(ctx, s.pool, normalizeEmail(email))
	if errors.Is(err, repos.ErrNotFound) {
		_, _ = auth.VerifyPassword(password, s.dummyHash)
		return Session{}, errInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}

	ok, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errInvalidCredentials
	}
	// Only after the password checks out, so this doesn't reveal which emails exist.
	if user.SuspendedAt != nil {
		return Session{}, suspendedError(user)
	}
	return s.issue(ctx, s.pool, user)
}

// Refresh rotates a refresh token. Presenting an already-revoked token is
// treated as theft: every session for that user is revoked.
func (s *AuthService) Refresh(ctx context.Context, rawToken string) (Session, error) {
	if rawToken == "" {
		return Session{}, errInvalidSession
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tok, err := repos.LockRefreshToken(ctx, tx, auth.HashRefreshToken(rawToken))
	if errors.Is(err, repos.ErrNotFound) {
		return Session{}, errInvalidSession
	}
	if err != nil {
		return Session{}, err
	}

	if tok.RevokedAt != nil {
		if err := repos.RevokeAllRefreshTokens(ctx, tx, tok.UserID); err != nil {
			return Session{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Session{}, err
		}
		return Session{}, errInvalidSession
	}
	if time.Now().After(tok.ExpiresAt) {
		return Session{}, errInvalidSession
	}

	if err := repos.RevokeRefreshToken(ctx, tx, tok.ID); err != nil {
		return Session{}, err
	}
	user, err := repos.GetUserByID(ctx, tx, tok.UserID)
	if err != nil {
		return Session{}, err
	}
	if user.SuspendedAt != nil {
		if err := repos.RevokeAllRefreshTokens(ctx, tx, user.ID); err != nil {
			return Session{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Session{}, err
		}
		return Session{}, suspendedError(user)
	}
	sess, err := s.issue(ctx, tx, user)
	if err != nil {
		return Session{}, err
	}
	return sess, tx.Commit(ctx)
}

// Logout revokes the given refresh token. It is a no-op for unknown tokens.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return repos.RevokeRefreshTokenByHash(ctx, s.pool, auth.HashRefreshToken(rawToken))
}

// Me returns the user for an authenticated request.
func (s *AuthService) Me(ctx context.Context, userID uuid.UUID) (models.User, error) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.Unauthorized("Account not found.")
	}
	return user, err
}

// AccountSettings returns the owner's notification preferences.
func (s *AuthService) AccountSettings(ctx context.Context, userID uuid.UUID) (models.AccountSettings, error) {
	settings, err := repos.GetAccountSettings(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AccountSettings{}, apierr.Unauthorized("Account not found.")
	}
	return settings, err
}

// UpdateAccountSettings saves the owner's notification preferences.
func (s *AuthService) UpdateAccountSettings(ctx context.Context, userID uuid.UUID, settings models.AccountSettings) (models.AccountSettings, error) {
	updated, err := repos.UpdateAccountSettings(ctx, s.pool, userID, settings)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AccountSettings{}, apierr.Unauthorized("Account not found.")
	}
	return updated, err
}

// ChangePassword checks the current password, stores a new one, and signs out
// every other session. keepRefresh is the raw refresh cookie to leave active.
func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, current, next, keepRefresh string) error {
	if n := utf8.RuneCountInString(next); n < minPasswordLen || n > maxPasswordLen {
		return apierr.Validation(fmt.Sprintf("Password must be between %d and %d characters.", minPasswordLen, maxPasswordLen))
	}
	if next == current {
		return apierr.Validation("Choose a new password.")
	}

	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.Unauthorized("Account not found.")
	}
	if err != nil {
		return err
	}
	ok, err := auth.VerifyPassword(current, user.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		// A form error, not an expired session, so the client does not refresh and retry.
		return apierr.Validation("Current password is incorrect.")
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}
	keepHash := ""
	if keepRefresh != "" {
		keepHash = auth.HashRefreshToken(keepRefresh)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.UpdatePasswordHash(ctx, tx, userID, hash); err != nil {
			if errors.Is(err, repos.ErrNotFound) {
				return apierr.Unauthorized("Account not found.")
			}
			return err
		}
		return repos.RevokeOtherRefreshTokens(ctx, tx, userID, keepHash)
	})
}

func (s *AuthService) issue(ctx context.Context, db repos.DBTX, user models.User) (Session, error) {
	access, accessExp, err := s.signer.Sign(user.ID, user.Email)
	if err != nil {
		return Session{}, err
	}
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return Session{}, err
	}
	refreshExp := time.Now().Add(s.refreshTTL)
	if err := repos.CreateRefreshToken(ctx, db, user.ID, hash, refreshExp); err != nil {
		return Session{}, err
	}
	return Session{
		User:             user,
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     raw,
		RefreshExpiresAt: refreshExp,
	}, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
