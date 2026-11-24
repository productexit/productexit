package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// listingPublicSQL is true once a listing is visible to people without early
// access. It expects the listings table aliased as l.
const listingPublicSQL = `COALESCE(l.public_at, l.published_at) <= now()`

// publicAtSQL is the public_at of a listing being published now. It expects the
// listings table to be the one updated.
const publicAtSQL = `now() + make_interval(hours => CASE WHEN early_access_opt_out THEN 0 ELSE
	GREATEST(COALESCE((SELECT (value #>> '{}')::int FROM platform_settings WHERE key = 'early_access_hours'), 48), 0) END)`

// ListingVisibility reports when a listing becomes public and who sells it.
func ListingVisibility(ctx context.Context, db DBTX, listingID uuid.UUID) (publicAt *time.Time, public bool, sellerID uuid.UUID, err error) {
	err = db.QueryRow(ctx, `SELECT COALESCE(l.public_at, l.published_at), COALESCE(`+listingPublicSQL+`, false), p.owner_id
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID).Scan(&publicAt, &public, &sellerID)
	return publicAt, public, sellerID, translate(err)
}

// ShowListingToEveryone ends a listing's early-access window, now and on any
// later publish of it.
func ShowListingToEveryone(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	// Featured placements that were waiting for the public date start now, and
	// the premium homepage days move up with them.
	if _, err := db.Exec(ctx, `UPDATE entitlements e SET starts_at = e.starts_at - (l.public_at - now()),
			ends_at = e.ends_at - (l.public_at - now())
		FROM listings l WHERE l.id = $1 AND l.public_at > now() AND e.subject_id = l.product_id
		AND `+featuredEntitlementSQL+` AND e.revoked_at IS NULL AND e.starts_at > now()`, listingID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE listings SET early_access_opt_out = TRUE,
		homepage_until = CASE WHEN public_at > now() THEN homepage_until - (public_at - now()) ELSE homepage_until END,
		public_at = CASE WHEN public_at > now() THEN now() ELSE public_at END, updated_at = now() WHERE id = $1`, listingID)
	return err
}

// MarkPublicMatched records that saved searches saw the listing as public.
func MarkPublicMatched(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET public_matched_at = now() WHERE id = $1 AND public_matched_at IS NULL`, listingID)
	return err
}

// NewlyPublicListings locks published listings whose early access has ended and
// that saved searches haven't been matched against yet.
func NewlyPublicListings(ctx context.Context, db DBTX, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT l.id FROM listings l WHERE l.status = 'published' AND l.public_matched_at IS NULL
		AND `+listingPublicSQL+` ORDER BY l.public_at, l.id LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// StartGrace keeps a subscription entitlement alive for the grace period after a
// failed payment. Only the first failure sets the deadline.
func StartGrace(ctx context.Context, db DBTX, id uuid.UUID, until time.Time) error {
	_, err := db.Exec(ctx, `UPDATE entitlements SET grace_until = COALESCE(grace_until, $2),
		ends_at = LEAST(ends_at, now()) WHERE id = $1 AND revoked_at IS NULL`, id, until)
	return err
}

// InGrace reports whether the entitlement is inside a running grace period.
func InGrace(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT COALESCE(grace_until > now(), false) FROM entitlements WHERE id = $1`, id).Scan(&ok)
	return ok, translate(err)
}
