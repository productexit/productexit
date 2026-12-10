package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// activeListingPromotionSQL is true for listing alias l while an admin's
// promotion of it is in force.
const activeListingPromotionSQL = `EXISTS (SELECT 1 FROM listing_promotions lp WHERE lp.listing_id = l.id
	AND lp.ended_at IS NULL AND (lp.ends_at IS NULL OR lp.ends_at > now()))`

// UpsertListingPromotion sets the listing's promotion, replacing any earlier
// one (ended or not) and making it active again.
func UpsertListingPromotion(ctx context.Context, db DBTX, listingID, adminID uuid.UUID, rule string, endsAt *time.Time, note string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO listing_promotions (listing_id, end_rule, ends_at, note, created_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (listing_id) DO UPDATE SET end_rule = EXCLUDED.end_rule, ends_at = EXCLUDED.ends_at,
			note = EXCLUDED.note, created_by = EXCLUDED.created_by, created_at = now(),
			ended_at = NULL, ended_by = NULL, end_reason = NULL`,
		listingID, rule, endsAt, note, adminID)
	return translate(err)
}

// EndListingPromotion stamps an active promotion as ended and reports whether
// there was one. endedBy is nil for an automatic end (a sale or a removal).
func EndListingPromotion(ctx context.Context, db DBTX, listingID uuid.UUID, endedBy *uuid.UUID, reason string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE listing_promotions SET ended_at = now(), ended_by = $2, end_reason = $3
		WHERE listing_id = $1 AND ended_at IS NULL AND (ends_at IS NULL OR ends_at > now())`,
		listingID, endedBy, reason)
	if err != nil {
		return false, translate(err)
	}
	return tag.RowsAffected() > 0, nil
}

// GetListingPromotion returns the listing's promotion, or nil when it has none.
func GetListingPromotion(ctx context.Context, db DBTX, listingID uuid.UUID) (*models.ListingPromotion, error) {
	var p models.ListingPromotion
	err := db.QueryRow(ctx, `
		SELECT lp.end_rule, lp.ends_at, lp.note, COALESCE(u.display_name, ''), lp.created_at, lp.ended_at,
		       COALESCE(lp.end_reason, ''),
		       lp.ended_at IS NULL AND (lp.ends_at IS NULL OR lp.ends_at > now())
		FROM listing_promotions lp JOIN users u ON u.id = lp.created_by
		WHERE lp.listing_id = $1`, listingID).
		Scan(&p.EndRule, &p.EndsAt, &p.Note, &p.CreatedByName, &p.CreatedAt, &p.EndedAt, &p.EndReason, &p.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err = translate(err); err != nil {
		return nil, err
	}
	return &p, nil
}
