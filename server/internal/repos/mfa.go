package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MFARow is a user's two-factor state. EnabledAt is nil while setup is pending.
type MFARow struct {
	UserID       uuid.UUID
	SecretEnc    string
	EnabledAt    *time.Time
	LastUsedStep int64
	StepUpAt     *time.Time
}

// RecoveryCodeRow is one stored (hashed) recovery code.
type RecoveryCodeRow struct {
	ID   uuid.UUID
	Hash string
}

// GetMFA loads a user's two-factor row. ErrNotFound when there is none.
func GetMFA(ctx context.Context, db DBTX, userID uuid.UUID) (MFARow, error) {
	var m MFARow
	err := db.QueryRow(ctx,
		`SELECT user_id, totp_secret_enc, enabled_at, last_used_step, step_up_at FROM user_mfa WHERE user_id = $1`,
		userID).Scan(&m.UserID, &m.SecretEnc, &m.EnabledAt, &m.LastUsedStep, &m.StepUpAt)
	return m, translate(err)
}

// LockMFA loads the row with a lock, for the steps that must not race (use inside a tx).
func LockMFA(ctx context.Context, db DBTX, userID uuid.UUID) (MFARow, error) {
	var m MFARow
	err := db.QueryRow(ctx,
		`SELECT user_id, totp_secret_enc, enabled_at, last_used_step, step_up_at FROM user_mfa WHERE user_id = $1 FOR UPDATE`,
		userID).Scan(&m.UserID, &m.SecretEnc, &m.EnabledAt, &m.LastUsedStep, &m.StepUpAt)
	return m, translate(err)
}

// MFAEnabled reports whether the user has confirmed two-factor.
func MFAEnabled(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	var on bool
	err := db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM user_mfa WHERE user_id = $1 AND enabled_at IS NOT NULL)`,
		userID).Scan(&on)
	return on, err
}

// SetPendingMFA stores a new secret for a user who hasn't confirmed one yet.
// It returns false (and changes nothing) when two-factor is already on.
func SetPendingMFA(ctx context.Context, db DBTX, userID uuid.UUID, secretEnc string) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO user_mfa (user_id, totp_secret_enc, last_used_step, updated_at)
		VALUES ($1, $2, -1, now())
		ON CONFLICT (user_id) DO UPDATE
		   SET totp_secret_enc = EXCLUDED.totp_secret_enc, last_used_step = -1, step_up_at = NULL, updated_at = now()
		 WHERE user_mfa.enabled_at IS NULL`,
		userID, secretEnc)
	if err != nil {
		return false, translate(err)
	}
	return tag.RowsAffected() == 1, nil
}

// ClaimTOTPStep records step as used if it is later than the last one. It
// returns false when the step was already used, so a code can't be replayed,
// even by two requests at once.
func ClaimTOTPStep(ctx context.Context, db DBTX, userID uuid.UUID, step int64) (bool, error) {
	tag, err := db.Exec(ctx,
		`UPDATE user_mfa SET last_used_step = $2, updated_at = now() WHERE user_id = $1 AND last_used_step < $2`,
		userID, step)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ConfirmMFA turns two-factor on.
func ConfirmMFA(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx,
		`UPDATE user_mfa SET enabled_at = now(), step_up_at = now(), updated_at = now() WHERE user_id = $1`,
		userID)
	return err
}

// MarkStepUp records a fresh second factor for sensitive actions.
func MarkStepUp(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE user_mfa SET step_up_at = now(), updated_at = now() WHERE user_id = $1`, userID)
	return err
}

// DeleteMFA removes the secret and every recovery code.
func DeleteMFA(ctx context.Context, db DBTX, userID uuid.UUID) error {
	if _, err := db.Exec(ctx, `DELETE FROM mfa_recovery_codes WHERE user_id = $1`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM user_mfa WHERE user_id = $1`, userID)
	return err
}

// DeletePendingMFA drops a setup that was never confirmed. Two-factor that is
// on stays on.
func DeletePendingMFA(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM user_mfa WHERE user_id = $1 AND enabled_at IS NULL`, userID)
	return err
}

// ReplaceRecoveryCodes drops every recovery code for the user and stores new hashes.
func ReplaceRecoveryCodes(ctx context.Context, db DBTX, userID uuid.UUID, hashes []string) error {
	if _, err := db.Exec(ctx, `DELETE FROM mfa_recovery_codes WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for _, h := range hashes {
		if _, err := db.Exec(ctx, `INSERT INTO mfa_recovery_codes (user_id, code_hash) VALUES ($1, $2)`, userID, h); err != nil {
			return err
		}
	}
	return nil
}

// UnusedRecoveryCodes lists the codes that can still be spent.
func UnusedRecoveryCodes(ctx context.Context, db DBTX, userID uuid.UUID) ([]RecoveryCodeRow, error) {
	rows, err := db.Query(ctx,
		`SELECT id, code_hash FROM mfa_recovery_codes WHERE user_id = $1 AND used_at IS NULL ORDER BY created_at, id`,
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecoveryCodeRow
	for rows.Next() {
		var r RecoveryCodeRow
		if err := rows.Scan(&r.ID, &r.Hash); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SpendRecoveryCode marks one code used. False if someone else spent it first.
func SpendRecoveryCode(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE mfa_recovery_codes SET used_at = now() WHERE id = $1 AND used_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// CountRecoveryCodes returns how many unused codes the user has left.
func CountRecoveryCodes(ctx context.Context, db DBTX, userID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx,
		`SELECT count(*) FROM mfa_recovery_codes WHERE user_id = $1 AND used_at IS NULL`, userID).Scan(&n)
	return n, err
}

// CreateMFAReset opens a reset for the user. False when one is already pending.
func CreateMFAReset(ctx context.Context, db DBTX, userID, requestedBy uuid.UUID, sessionAtRequest string) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO mfa_reset_requests (user_id, requested_by, session_at_request)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) WHERE status = 'pending' DO NOTHING`, userID, requestedBy, sessionAtRequest)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// PendingMFAReset returns the open reset for a user, and the session on file when it was asked for.
func PendingMFAReset(ctx context.Context, db DBTX, userID uuid.UUID) (sessionAtRequest string, found bool, err error) {
	err = db.QueryRow(ctx, `SELECT session_at_request FROM mfa_reset_requests WHERE user_id = $1 AND status = 'pending'`, userID).
		Scan(&sessionAtRequest)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return sessionAtRequest, err == nil, err
}

// CompleteMFAReset closes the pending reset for a user.
func CompleteMFAReset(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE mfa_reset_requests SET status = 'completed', completed_at = now()
		WHERE user_id = $1 AND status = 'pending'`, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
