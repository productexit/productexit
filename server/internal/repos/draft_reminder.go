package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// draftToRemindSQL is whether listing l (of product p) is a draft its seller
// started and left alone: never submitted, published or restored by staff, not
// reminded about yet, and not edited since $1. $2 is whether channels can be
// listed; while they can't, a channel's draft couldn't be finished.
const draftToRemindSQL = `l.status = 'draft' AND l.published_at IS NULL AND l.submitted_at IS NULL
	AND l.draft_reminded_at IS NULL
	AND l.updated_at <= $1 AND p.updated_at <= $1
	AND ($2::boolean OR p.asset_type <> 'social_channel')
	AND NOT EXISTS (SELECT 1 FROM audit_log a
	                 WHERE a.entity = 'listing' AND a.entity_id = l.id::text AND a.action = 'listing.restored')`

// DraftSeller is someone with an unfinished draft to be reminded about.
type DraftSeller struct {
	ID       uuid.UUID
	Timezone string
}

// SellersWithForgottenDrafts lists the sellers with a draft started by
// startedBy and not edited since quietSince. Only a confirmed address is
// written to: anyone can type someone else's at signup.
func SellersWithForgottenDrafts(ctx context.Context, db DBTX, startedBy, quietSince time.Time, channels bool) ([]DraftSeller, error) {
	rows, err := db.Query(ctx, `
		SELECT u.id, u.timezone FROM users u
		 WHERE u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL
		   AND u.deleted_at IS NULL AND u.deletion_scheduled_for IS NULL
		   AND EXISTS (SELECT 1 FROM listings l JOIN products p ON p.id = l.product_id
		                WHERE p.owner_id = u.id AND l.created_at <= $3 AND `+draftToRemindSQL+`)
		 ORDER BY u.id`, quietSince, channels, startedBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DraftSeller
	for rows.Next() {
		var s DraftSeller
		if err := rows.Scan(&s.ID, &s.Timezone); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ForgottenDraft is one draft to mention in a reminder.
type ForgottenDraft struct {
	ListingID uuid.UUID
	StartedAt time.Time
}

// LockForgottenDrafts locks a seller's drafts not edited since quietSince,
// oldest first, skipping any that another transaction is working on.
func LockForgottenDrafts(ctx context.Context, db DBTX, sellerID uuid.UUID, quietSince time.Time, channels bool) ([]ForgottenDraft, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, l.created_at FROM listings l JOIN products p ON p.id = l.product_id
		 WHERE p.owner_id = $3 AND `+draftToRemindSQL+`
		 ORDER BY l.created_at, l.id FOR UPDATE OF l SKIP LOCKED`, quietSince, channels, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ForgottenDraft
	for rows.Next() {
		var d ForgottenDraft
		if err := rows.Scan(&d.ListingID, &d.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// MarkDraftsReminded records that the seller was reminded about these drafts.
// It leaves updated_at alone: the seller changed nothing.
func MarkDraftsReminded(ctx context.Context, db DBTX, listingIDs []uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET draft_reminded_at = now() WHERE id = ANY($1)`, listingIDs)
	return err
}
