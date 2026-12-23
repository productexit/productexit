package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// BidRow is a bid with the bidder's per-auction alias number (1 = first to bid).
type BidRow struct {
	ID          uuid.UUID
	BidderID    uuid.UUID
	AliasNumber int
	AmountCents int64
	CreatedAt   time.Time
}

// ListingBids returns the highest standing (not voided) bids first, each with a stable alias number
// assigned in order of each bidder's first bid.
func ListingBids(ctx context.Context, db DBTX, listingID uuid.UUID, limit int) ([]BidRow, error) {
	rows, err := db.Query(ctx, `
		WITH aliases AS (
		    SELECT bidder_id, row_number() OVER (ORDER BY min(created_at), bidder_id)::int AS n
		    FROM bids WHERE listing_id = $1 AND voided_at IS NULL GROUP BY bidder_id
		)
		SELECT b.id, b.bidder_id, a.n, b.amount_cents, b.created_at
		FROM bids b JOIN aliases a ON a.bidder_id = b.bidder_id
		WHERE b.listing_id = $1 AND b.voided_at IS NULL
		ORDER BY b.amount_cents DESC, b.created_at
		LIMIT $2`, listingID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BidRow{}
	for rows.Next() {
		var b BidRow
		if err := rows.Scan(&b.ID, &b.BidderID, &b.AliasNumber, &b.AmountCents, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// TopBid returns the highest standing (not voided) bid on a listing. ErrNotFound when there are none.
func TopBid(ctx context.Context, db DBTX, listingID uuid.UUID) (BidRow, error) {
	var b BidRow
	err := db.QueryRow(ctx, `
		SELECT id, bidder_id, amount_cents, created_at FROM bids WHERE listing_id = $1 AND voided_at IS NULL
		ORDER BY amount_cents DESC, created_at LIMIT 1`, listingID).Scan(&b.ID, &b.BidderID, &b.AmountCents, &b.CreatedAt)
	return b, translate(err)
}

// InsertBid records a bid. Callers hold the listing lock and validated the amount.
func InsertBid(ctx context.Context, db DBTX, listingID, bidderID uuid.UUID, amountCents int64) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx,
		`INSERT INTO bids (listing_id, bidder_id, amount_cents) VALUES ($1, $2, $3) RETURNING id`,
		listingID, bidderID, amountCents).Scan(&id)
	return id, translate(err)
}

// SetAuctionState updates the denormalized bidding state after a bid.
func SetAuctionState(ctx context.Context, db DBTX, listingID uuid.UUID, currentCents int64, highBidder uuid.UUID, endsAt time.Time) error {
	_, err := db.Exec(ctx, `
		UPDATE listings SET current_bid_cents = $2, high_bidder_id = $3, bid_count = bid_count + 1, ends_at = $4,
		    updated_at = now()
		WHERE id = $1`, listingID, currentCents, highBidder, endsAt)
	return err
}

// LockDueAuctions locks up to limit published auctions whose end time has
// passed, skipping exclude. SKIP LOCKED lets several API instances close auctions safely.
func LockDueAuctions(ctx context.Context, db DBTX, limit int, exclude []uuid.UUID) ([]uuid.UUID, error) {
	if exclude == nil {
		exclude = []uuid.UUID{}
	}
	rows, err := db.Query(ctx, `
		SELECT id FROM listings
		WHERE listing_type = 'auction' AND status = 'published' AND ends_at <= now() AND id <> ALL($2)
		ORDER BY ends_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit, exclude)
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

// HasBidFrom reports whether the user has a standing bid on the listing.
func HasBidFrom(ctx context.Context, db DBTX, listingID, userID uuid.UUID) (bool, error) {
	var one int
	err := db.QueryRow(ctx, `SELECT 1 FROM bids WHERE listing_id = $1 AND bidder_id = $2 AND voided_at IS NULL LIMIT 1`, listingID, userID).Scan(&one)
	if errors.Is(translate(err), ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
