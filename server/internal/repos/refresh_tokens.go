package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// CreateRefreshToken stores a hashed refresh token and returns its id.
func CreateRefreshToken(ctx context.Context, db DBTX, userID uuid.UUID, hash string, expiresAt time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3) RETURNING id`,
		userID, hash, expiresAt).Scan(&id)
	return id, translate(err)
}

// RefreshTokenOwner returns whose token this is, without locking anything.
func RefreshTokenOwner(ctx context.Context, db DBTX, hash string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT user_id FROM refresh_tokens WHERE token_hash = $1`, hash).Scan(&id)
	return id, translate(err)
}

// LockUserSessions serializes changes to one user's refresh tokens until the
// transaction ends. Everything that rotates or revokes tokens must hold the
// user's row lock first (updating the user row takes it too). Otherwise a
// revocation could miss a successor that a concurrent rotation is inserting.
func LockUserSessions(ctx context.Context, db DBTX, userID uuid.UUID) error {
	var id uuid.UUID
	return translate(db.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID).Scan(&id))
}

const refreshRowColumns = `id, user_id, token_hash, expires_at, revoked_at, replaced_by, grace_nonce, grace_uses`

// LockRefreshToken loads a token by hash with a row lock (use inside a tx).
// RotatedRecently is true when it was revoked less than graceWindow ago.
func LockRefreshToken(ctx context.Context, db DBTX, hash string, graceWindow time.Duration) (models.RefreshToken, error) {
	var t models.RefreshToken
	err := db.QueryRow(ctx,
		`SELECT `+refreshRowColumns+`,
		        COALESCE(revoked_at > clock_timestamp() - make_interval(secs => $2), false)
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`,
		hash, graceWindow.Seconds()).
		Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt, &t.ReplacedBy, &t.GraceNonce, &t.GraceUses, &t.RotatedRecently)
	return t, translate(err)
}

// LockRefreshTokenByID loads a token by id with a row lock (use inside a tx).
func LockRefreshTokenByID(ctx context.Context, db DBTX, id uuid.UUID) (models.RefreshToken, error) {
	var t models.RefreshToken
	err := db.QueryRow(ctx,
		`SELECT `+refreshRowColumns+` FROM refresh_tokens WHERE id = $1 FOR UPDATE`, id).
		Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt, &t.ReplacedBy, &t.GraceNonce, &t.GraceUses)
	return t, translate(err)
}

// RotateRefreshToken revokes a token in favour of its successor and opens its
// reuse grace. The grace on the token before it closes: its successor is spent.
func RotateRefreshToken(ctx context.Context, db DBTX, id, successorID uuid.UUID, nonce []byte) error {
	if _, err := db.Exec(ctx, `UPDATE refresh_tokens SET grace_nonce = NULL WHERE replaced_by = $1`, id); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = clock_timestamp(), replaced_by = $2, grace_nonce = $3
		WHERE id = $1 AND revoked_at IS NULL`, id, successorID, nonce)
	return err
}

// CountRefreshGraceUse records one more accepted reuse of a rotated token.
func CountRefreshGraceUse(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE refresh_tokens SET grace_uses = grace_uses + 1 WHERE id = $1`, id)
	return err
}

// RevokeRefreshChain signs out the session a token belongs to: the token and
// every successor rotated from it, so a stale cookie still ends the session.
// Reuse grace is closed along the whole chain.
func RevokeRefreshChain(ctx context.Context, db DBTX, hash string) error {
	_, err := db.Exec(ctx, `
		WITH RECURSIVE chain AS (
			SELECT id, replaced_by FROM refresh_tokens WHERE token_hash = $1
			UNION
			SELECT t.id, t.replaced_by FROM refresh_tokens t JOIN chain c ON t.id = c.replaced_by
		)
		UPDATE refresh_tokens
		SET revoked_at = COALESCE(revoked_at, now()), grace_nonce = NULL
		WHERE id IN (SELECT id FROM chain) OR replaced_by IN (SELECT id FROM chain)`, hash)
	return err
}

// LiveRefreshTokenID returns the id of a user's token if it can still be used:
// not rotated, revoked or expired. ErrNotFound otherwise.
func LiveRefreshTokenID(ctx context.Context, db DBTX, userID uuid.UUID, hash string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT id FROM refresh_tokens
		WHERE token_hash = $1 AND user_id = $2 AND revoked_at IS NULL AND expires_at > now()`, hash, userID).Scan(&id)
	return id, translate(err)
}

// LiveRefreshChainEnd returns the hash of the live token at the end of a
// token's rotations, which is the token itself if it was never rotated.
// ErrNotFound when the session has ended. Hold the user lock.
func LiveRefreshChainEnd(ctx context.Context, db DBTX, userID, id uuid.UUID) (string, error) {
	var hash string
	err := db.QueryRow(ctx, `
		WITH RECURSIVE chain AS (
			SELECT id, replaced_by FROM refresh_tokens WHERE id = $1
			UNION
			SELECT t.id, t.replaced_by FROM refresh_tokens t JOIN chain c ON t.id = c.replaced_by
		)
		SELECT t.token_hash FROM refresh_tokens t JOIN chain c ON c.id = t.id
		WHERE t.user_id = $2 AND t.replaced_by IS NULL AND t.revoked_at IS NULL`, id, userID).Scan(&hash)
	return hash, translate(err)
}

// RevokeAllRefreshTokens revokes every active token for a user and closes all
// reuse grace, so no earlier token can bring a session back.
func RevokeAllRefreshTokens(ctx context.Context, db DBTX, userID uuid.UUID) error {
	return RevokeOtherRefreshTokens(ctx, db, userID, "")
}

// RevokeOtherRefreshTokens revokes every active token for a user except keepHash.
// An empty keepHash revokes them all. Reuse grace closes for every token,
// including the ones that led to the kept session.
func RevokeOtherRefreshTokens(ctx context.Context, db DBTX, userID uuid.UUID, keepHash string) error {
	_, err := db.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = CASE WHEN token_hash = $2 THEN revoked_at ELSE COALESCE(revoked_at, now()) END,
		    grace_nonce = NULL
		WHERE user_id = $1 AND (revoked_at IS NULL OR grace_nonce IS NOT NULL)`, userID, keepHash)
	return err
}
