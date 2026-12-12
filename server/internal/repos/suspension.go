package repos

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

// Bid void reasons (bids.void_reason).
const (
	BidVoidListingRemoved  = "listing_removed"
	BidVoidBidderSuspended = "bidder_suspended"
)

// SellerListingForSuspension is one of a suspended seller's listings that is
// on the market or in a deal.
type SellerListingForSuspension struct {
	ID     uuid.UUID
	Status string
}

// LockMarketActivity locks everything a suspension may change that other
// market actions also lock: the open deals on the user's listings, then those
// listings and the ones where the user has a pending offer or a standing bid.
// Everything else takes a deal, a listing and its offers in that order, and
// rows of one kind by id, so a suspension can't deadlock with them. Call it
// before locking the user's own row, which inserts in those actions refer to.
func LockMarketActivity(ctx context.Context, db DBTX, userID uuid.UUID) error {
	if _, err := db.Exec(ctx, `
		SELECT id FROM deals WHERE seller_id = $1 AND status NOT IN ('completed', 'cancelled', 'refunded')
		ORDER BY id FOR UPDATE`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		SELECT l.id FROM listings l
		WHERE (l.status IN ('published', 'pending_review', 'ended', 'under_offer')
		       AND l.product_id IN (SELECT id FROM products WHERE owner_id = $1))
		   OR l.id IN (SELECT listing_id FROM offers WHERE buyer_id = $1 AND status = 'pending')
		   OR (l.listing_type = 'auction' AND l.status = 'published'
		       AND l.id IN (SELECT listing_id FROM bids WHERE bidder_id = $1 AND voided_at IS NULL))
		ORDER BY l.id FOR UPDATE OF l`, userID)
	return err
}

// AccountStanding reports whether an account is suspended or deleted. It holds
// the row against a suspension until the transaction ends.
func AccountStanding(ctx context.Context, db DBTX, userID uuid.UUID) (suspended, deleted bool, err error) {
	err = db.QueryRow(ctx, `SELECT suspended_at IS NOT NULL, deleted_at IS NOT NULL FROM users WHERE id = $1 FOR KEY SHARE`, userID).
		Scan(&suspended, &deleted)
	return suspended, deleted, translate(err)
}

// SellerMarketListings locks the seller's listings that buyers can reach:
// published, in review, ended (a counter to the high bidder is still
// possible) and under offer. Drafts and finished listings are left out.
func SellerMarketListings(ctx context.Context, db DBTX, sellerID uuid.UUID) ([]SellerListingForSuspension, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, l.status FROM listings l JOIN products p ON p.id = l.product_id
		WHERE p.owner_id = $1 AND l.status IN ('published', 'pending_review', 'ended', 'under_offer')
		ORDER BY l.created_at
		FOR UPDATE OF l`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SellerListingForSuspension
	for rows.Next() {
		var l SellerListingForSuspension
		if err := rows.Scan(&l.ID, &l.Status); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MarkListingSuspensionRemoved records that the seller's suspension removed
// the listing, so reinstatement can restore it.
func MarkListingSuspensionRemoved(ctx context.Context, db DBTX, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE listings SET suspension_removed_at = now() WHERE id = $1`, listingID)
	return err
}

// SuspensionRemovedListings locks the seller's listings that their suspension
// removed and that are still removed.
func SuspensionRemovedListings(ctx context.Context, db DBTX, sellerID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id
		WHERE p.owner_id = $1 AND l.status = 'removed' AND l.suspension_removed_at IS NOT NULL
		ORDER BY l.created_at
		FOR UPDATE OF l`, sellerID)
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

// VoidListingBids voids every standing bid on a listing and clears its
// bidding state. It returns each bidder once, with their highest voided bid.
func VoidListingBids(ctx context.Context, db DBTX, listingID uuid.UUID, reason string) ([]BidRow, error) {
	rows, err := db.Query(ctx, `
		WITH v AS (
		    UPDATE bids SET voided_at = now(), void_reason = $2
		    WHERE listing_id = $1 AND voided_at IS NULL
		    RETURNING id, bidder_id, amount_cents, created_at
		)
		SELECT DISTINCT ON (bidder_id) id, bidder_id, amount_cents, created_at
		FROM v ORDER BY bidder_id, amount_cents DESC`, listingID, reason)
	if err != nil {
		return nil, err
	}
	out, err := scanBidRows(rows)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(ctx, `UPDATE listings SET current_bid_cents = NULL, high_bidder_id = NULL, bid_count = 0, updated_at = now()
		WHERE id = $1`, listingID)
	return out, err
}

// LiveAuctionsBidOnBy locks the published auctions where the user has a
// standing bid.
func LiveAuctionsBidOnBy(ctx context.Context, db DBTX, bidderID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id FROM listings l
		WHERE l.listing_type = 'auction' AND l.status = 'published'
		  AND EXISTS (SELECT 1 FROM bids b WHERE b.listing_id = l.id AND b.bidder_id = $1 AND b.voided_at IS NULL)
		ORDER BY l.id
		FOR UPDATE OF l`, bidderID)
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

// VoidBidderBids voids one bidder's standing bids on a listing and rebuilds
// the listing's high bid and count from the bids left. It returns how many
// bids were voided. The caller holds the listing lock.
func VoidBidderBids(ctx context.Context, db DBTX, listingID, bidderID uuid.UUID, reason string) (int, error) {
	tag, err := db.Exec(ctx, `UPDATE bids SET voided_at = now(), void_reason = $3
		WHERE listing_id = $1 AND bidder_id = $2 AND voided_at IS NULL`, listingID, bidderID, reason)
	if err != nil {
		return 0, err
	}
	_, err = db.Exec(ctx, `
		UPDATE listings SET
		    current_bid_cents = (SELECT max(amount_cents) FROM bids WHERE listing_id = $1 AND voided_at IS NULL),
		    high_bidder_id = (SELECT bidder_id FROM bids WHERE listing_id = $1 AND voided_at IS NULL
		                      ORDER BY amount_cents DESC, created_at LIMIT 1),
		    bid_count = (SELECT count(*)::int FROM bids WHERE listing_id = $1 AND voided_at IS NULL),
		    updated_at = now()
		WHERE id = $1`, listingID)
	return int(tag.RowsAffected()), err
}

func scanBidRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]BidRow, error) {
	defer rows.Close()
	out := []BidRow{}
	for rows.Next() {
		var b BidRow
		if err := rows.Scan(&b.ID, &b.BidderID, &b.AmountCents, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SuspendedPartyDeal is an open deal with the suspended person on either side.
type SuspendedPartyDeal struct {
	ID        uuid.UUID
	ListingID uuid.UUID
	Status    string
	Role      string // buyer | seller
}

// OpenDealsOfUser returns the user's deals that are not finished.
func OpenDealsOfUser(ctx context.Context, db DBTX, userID uuid.UUID) ([]SuspendedPartyDeal, error) {
	rows, err := db.Query(ctx, `
		SELECT id, listing_id, status, CASE WHEN buyer_id = $1 THEN 'buyer' ELSE 'seller' END
		FROM deals
		WHERE (buyer_id = $1 OR seller_id = $1) AND status NOT IN ('completed', 'cancelled', 'refunded')
		ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SuspendedPartyDeal
	for rows.Next() {
		var d SuspendedPartyDeal
		if err := rows.Scan(&d.ID, &d.ListingID, &d.Status, &d.Role); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// PendingOffersByBuyer lists the pending row of every negotiation the user is
// the buyer in (their own offer or a seller's counter to them). It locks
// nothing: lock each listing, then the offer, and check it is still pending.
func PendingOffersByBuyer(ctx context.Context, db DBTX, buyerID uuid.UUID) ([]OfferRow, error) {
	rows, err := db.Query(ctx, `
		SELECT id, listing_id, buyer_id, amount_cents, currency, status FROM offers
		WHERE buyer_id = $1 AND status = 'pending' ORDER BY created_at`, buyerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OfferRow
	for rows.Next() {
		var o OfferRow
		if err := rows.Scan(&o.ID, &o.ListingID, &o.BuyerID, &o.AmountCents, &o.Currency, &o.Status); err != nil {
			return nil, err
		}
		o.Currency = strings.TrimSpace(o.Currency)
		out = append(out, o)
	}
	return out, rows.Err()
}
