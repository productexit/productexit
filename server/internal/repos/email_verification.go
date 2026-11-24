package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// EmailVerificationToken is a stored confirmation link (by hash).
type EmailVerificationToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Email     string
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// InvalidateEmailVerifications marks every unused confirmation link for a user as used.
func InvalidateEmailVerifications(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE email_verification_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, userID)
	return err
}

// CreateEmailVerification stores the hash of a new confirmation link for email.
func CreateEmailVerification(ctx context.Context, db DBTX, userID uuid.UUID, email, hash string, expiresAt time.Time) error {
	_, err := db.Exec(ctx,
		`INSERT INTO email_verification_tokens (user_id, email, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		userID, email, hash, expiresAt)
	return translate(err)
}

// LockEmailVerification loads a link by hash with a row lock (use inside a tx).
func LockEmailVerification(ctx context.Context, db DBTX, hash string) (EmailVerificationToken, error) {
	var t EmailVerificationToken
	err := db.QueryRow(ctx,
		`SELECT id, user_id, email, expires_at, used_at FROM email_verification_tokens WHERE token_hash = $1 FOR UPDATE`,
		hash).Scan(&t.ID, &t.UserID, &t.Email, &t.ExpiresAt, &t.UsedAt)
	return t, translate(err)
}

// MarkEmailVerified stamps the account as verified.
func MarkEmailVerified(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()), updated_at = now() WHERE id = $1`, userID)
	return err
}

// MarkAllEmailsVerified confirms every unconfirmed account. Development only.
func MarkAllEmailsVerified(ctx context.Context, db DBTX) error {
	_, err := db.Exec(ctx, `UPDATE users SET email_verified_at = now(), updated_at = now() WHERE email_verified_at IS NULL`)
	return err
}

// EmailVerifiedAt returns when the user's email was confirmed (nil if not).
// found is false when the user does not exist.
func EmailVerifiedAt(ctx context.Context, db DBTX, userID uuid.UUID) (at *time.Time, found bool, err error) {
	err = db.QueryRow(ctx, `SELECT email_verified_at FROM users WHERE id = $1`, userID).Scan(&at)
	if err != nil {
		if errors.Is(translate(err), ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return at, true, nil
}

// CountEmailVerificationsSince counts links issued to the user since t.
func CountEmailVerificationsSince(ctx context.Context, db DBTX, userID uuid.UUID, t time.Time) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM email_verification_tokens WHERE user_id = $1 AND created_at > $2`, userID, t).Scan(&n)
	return n, err
}

// UserInEscrowDeal reports whether the user is a party to a deal that
// Escrow.com has (or may have) recorded their address for: awaiting funding or
// later, or any deal with an escrow transaction.
func UserInEscrowDeal(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	var locked bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM deals d
			WHERE (d.buyer_id = $1 OR d.seller_id = $1)
			  AND (d.status IN ('awaiting_funding', 'handover_in_progress', 'inspection', 'completed', 'disputed', 'refunded')
			       OR EXISTS (SELECT 1 FROM escrow_transactions e WHERE e.deal_id = d.id)))`, userID).Scan(&locked)
	return locked, err
}

// SetUserEmail changes the address and clears verification.
func SetUserEmail(ctx context.Context, db DBTX, userID uuid.UUID, email string) error {
	tag, err := db.Exec(ctx, `UPDATE users SET email = $2, email_verified_at = NULL, updated_at = now() WHERE id = $1`, userID, email)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
