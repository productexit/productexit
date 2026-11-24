package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// CreateRefreshToken stores a hashed refresh token.
func CreateRefreshToken(ctx context.Context, db DBTX, userID uuid.UUID, hash string, expiresAt time.Time) error {
	_, err := db.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, hash, expiresAt)
	return translate(err)
}

// LockRefreshToken loads a token by hash with a row lock (use inside a tx).
func LockRefreshToken(ctx context.Context, db DBTX, hash string) (models.RefreshToken, error) {
	var t models.RefreshToken
	err := db.QueryRow(ctx,
		`SELECT id, user_id, expires_at, revoked_at FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`,
		hash).Scan(&t.ID, &t.UserID, &t.ExpiresAt, &t.RevokedAt)
	return t, translate(err)
}

// RevokeRefreshToken marks a single token revoked.
func RevokeRefreshToken(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	return err
}

// RevokeRefreshTokenByHash revokes a token if it exists.
func RevokeRefreshTokenByHash(ctx context.Context, db DBTX, hash string) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, hash)
	return err
}

// RevokeAllRefreshTokens revokes every active token for a user.
func RevokeAllRefreshTokens(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

// RevokeOtherRefreshTokens revokes every active token for a user except keepHash.
// An empty keepHash revokes them all.
func RevokeOtherRefreshTokens(ctx context.Context, db DBTX, userID uuid.UUID, keepHash string) error {
	_, err := db.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL AND token_hash <> $2`, userID, keepHash)
	return err
}
