package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// PasswordResetToken is a stored reset link (by hash).
type PasswordResetToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// InvalidatePasswordResets marks every unused reset link for a user as used.
func InvalidatePasswordResets(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE password_reset_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, userID)
	return err
}

// CreatePasswordReset stores the hash of a new reset link.
func CreatePasswordReset(ctx context.Context, db DBTX, userID uuid.UUID, hash string, expiresAt time.Time, ip string) error {
	_, err := db.Exec(ctx,
		`INSERT INTO password_reset_tokens (user_id, token_hash, expires_at, requested_ip) VALUES ($1, $2, $3, $4)`,
		userID, hash, expiresAt, ip)
	return translate(err)
}

// PasswordResetUsable reports whether a reset link could still be used. It takes
// no lock, so the caller must check again with LockPasswordReset.
func PasswordResetUsable(ctx context.Context, db DBTX, hash string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now())`, hash).Scan(&ok)
	return ok, err
}

// LockPasswordReset loads a reset link by hash with a row lock (use inside a tx).
func LockPasswordReset(ctx context.Context, db DBTX, hash string) (PasswordResetToken, error) {
	var t PasswordResetToken
	err := db.QueryRow(ctx,
		`SELECT id, user_id, expires_at, used_at FROM password_reset_tokens WHERE token_hash = $1 FOR UPDATE`,
		hash).Scan(&t.ID, &t.UserID, &t.ExpiresAt, &t.UsedAt)
	return t, translate(err)
}
