package repos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// EmailHash is the SHA-256 of a lowercased address. Suppression events store
// this instead of the address.
func EmailHash(email string) string {
	sum := sha256.Sum256([]byte(normalizeSuppressionEmail(email)))
	return hex.EncodeToString(sum[:])
}

func normalizeSuppressionEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// AddressSuppressed reports whether mail to email must stop. A live account
// and a newsletter signup are both checked. Recovery mail is decided by the caller.
func AddressSuppressed(ctx context.Context, db DBTX, email string) (bool, error) {
	email = normalizeSuppressionEmail(email)
	if email == "" {
		return false, nil
	}
	var on bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users
			WHERE email = $1 AND email_suppressed_at IS NOT NULL AND deleted_at IS NULL
		) OR EXISTS (
			SELECT 1 FROM newsletter_subscribers
			WHERE email = $1 AND suppressed_at IS NOT NULL
		)`, email).Scan(&on)
	return on, err
}

// SuppressionEvent is one webhook delivery for one address.
type SuppressionEvent struct {
	Email    string
	Reason   string
	Provider string
	EventID  string
	Summary  string
}

// InsertSuppressionEvent records a delivery. It reports false when this
// provider event was already stored for the address.
func InsertSuppressionEvent(ctx context.Context, db DBTX, e SuppressionEvent) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO email_suppression_events (email_hash, reason, provider, event_id, summary)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (provider, event_id, email_hash) DO NOTHING`,
		EmailHash(e.Email), e.Reason, e.Provider, e.EventID, e.Summary)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// AppliedSuppression is what a webhook changed. Ids are empty when the address
// was already suppressed for this reason.
type AppliedSuppression struct {
	UserIDs      []uuid.UUID
	SubscriberID uuid.UUID
}

// SuppressAddress marks every live account and newsletter signup with this
// address. Already-suppressed rows are left as they are, except a complaint
// replaces a hard bounce.
func SuppressAddress(ctx context.Context, db DBTX, email, reason string) (AppliedSuppression, error) {
	email = normalizeSuppressionEmail(email)
	var out AppliedSuppression
	rows, err := db.Query(ctx, `
		UPDATE users
		SET email_suppressed_at = COALESCE(email_suppressed_at, now()),
		    email_suppressed_reason = CASE
		        WHEN email_suppressed_at IS NULL THEN $2
		        WHEN email_suppressed_reason = 'hard_bounce' AND $2 = 'complaint' THEN 'complaint'
		        ELSE email_suppressed_reason
		    END,
		    updated_at = now()
		WHERE email = $1 AND deleted_at IS NULL
		  AND (email_suppressed_at IS NULL OR (email_suppressed_reason = 'hard_bounce' AND $2 = 'complaint'))
		RETURNING id`, email, reason)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		out.UserIDs = append(out.UserIDs, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	err = db.QueryRow(ctx, `
		UPDATE newsletter_subscribers
		SET suppressed_at = COALESCE(suppressed_at, now()),
		    suppressed_reason = CASE
		        WHEN suppressed_at IS NULL THEN $2
		        WHEN suppressed_reason = 'hard_bounce' AND $2 = 'complaint' THEN 'complaint'
		        ELSE suppressed_reason
		    END
		WHERE email = $1
		  AND (suppressed_at IS NULL OR (suppressed_reason = 'hard_bounce' AND $2 = 'complaint'))
		RETURNING id`, email, reason).Scan(&out.SubscriberID)
	if errors.Is(translate(err), ErrNotFound) {
		return out, nil
	}
	return out, err
}

// SkipPendingEmail marks queued mail to this address as skipped so it is not
// handed to SMTP.
func SkipPendingEmail(ctx context.Context, db DBTX, email, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE email_outbox
		SET status = 'skipped', last_error = $2
		WHERE status = 'pending'
		  AND (
		      user_id IN (SELECT id FROM users WHERE email = $1 AND deleted_at IS NULL)
		      OR subscriber_id IN (SELECT id FROM newsletter_subscribers WHERE email = $1)
		  )`, normalizeSuppressionEmail(email), reason)
	return err
}

// ClearEmailSuppression lifts suppression on an account and on the newsletter
// signup that shares its address. It reports ErrNotFound when the account
// was not suppressed, and returns the reason that was cleared.
func ClearEmailSuppression(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var email, reason string
	err := db.QueryRow(ctx, `
		WITH old AS (
			SELECT id, lower(email::text) AS email, email_suppressed_reason AS reason
			FROM users
			WHERE id = $1 AND email_suppressed_at IS NOT NULL
		), updated AS (
			UPDATE users
			SET email_suppressed_at = NULL, email_suppressed_reason = NULL, updated_at = now()
			WHERE id IN (SELECT id FROM old)
			RETURNING id
		)
		SELECT old.email, old.reason FROM old JOIN updated ON updated.id = old.id`, userID).Scan(&email, &reason)
	if err != nil {
		return "", translate(err)
	}
	if _, err := db.Exec(ctx, `
		UPDATE newsletter_subscribers
		SET suppressed_at = NULL, suppressed_reason = NULL
		WHERE email = $1 AND suppressed_at IS NOT NULL`, email); err != nil {
		return "", err
	}
	return reason, nil
}

// SyncUserSuppression makes an account follow the newsletter signup for email.
// A bounce on a previous address does not stay on the account, and an address
// that is already suppressed on the signup stays suppressed.
func SyncUserSuppression(ctx context.Context, db DBTX, userID uuid.UUID, email string) error {
	email = normalizeSuppressionEmail(email)
	var reason *string
	err := db.QueryRow(ctx, `
		SELECT suppressed_reason FROM newsletter_subscribers
		WHERE email = $1 AND suppressed_at IS NOT NULL`, email).Scan(&reason)
	if errors.Is(translate(err), ErrNotFound) {
		_, err = db.Exec(ctx, `
			UPDATE users
			SET email_suppressed_at = NULL, email_suppressed_reason = NULL, updated_at = now()
			WHERE id = $1 AND email_suppressed_at IS NOT NULL`, userID)
		return err
	}
	if err != nil {
		return translate(err)
	}
	_, err = db.Exec(ctx, `
		UPDATE users
		SET email_suppressed_at = COALESCE(email_suppressed_at, now()),
		    email_suppressed_reason = $2,
		    updated_at = now()
		WHERE id = $1 AND (email_suppressed_at IS NULL OR email_suppressed_reason IS DISTINCT FROM $2)`,
		userID, *reason)
	return err
}
