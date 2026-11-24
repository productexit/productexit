package repos

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sellbility/sellbility/server/internal/models"
)

// ListingForOffer is the listing state an offer decision depends on.
type ListingForOffer struct {
	ID               uuid.UUID
	ProductID        uuid.UUID
	SellerID         uuid.UUID
	Status           string
	ListingType      string
	ProductName      string
	AskingPriceCents int64 // fixed price, or the auction's starting bid
	Currency         string
	SupportDays      *int
	NonCompeteMonths *int
	// Auction state.
	ReservePriceCents *int64
	EndsAt            *time.Time
	CurrentBidCents   *int64
	BidCount          int
	HighBidderID      *uuid.UUID
}

// LockListing loads a listing with a row lock (use inside a tx).
func LockListing(ctx context.Context, db DBTX, id uuid.UUID) (ListingForOffer, error) {
	var l ListingForOffer
	err := db.QueryRow(ctx, `
		SELECT l.id, l.product_id, p.name, p.owner_id, l.status, l.listing_type, l.asking_price_cents, l.currency,
		       l.support_days, l.non_compete_months,
		       l.reserve_price_cents, l.ends_at, l.current_bid_cents, l.bid_count, l.high_bidder_id
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1 FOR UPDATE OF l`, id).
		Scan(&l.ID, &l.ProductID, &l.ProductName, &l.SellerID, &l.Status, &l.ListingType, &l.AskingPriceCents, &l.Currency,
			&l.SupportDays, &l.NonCompeteMonths,
			&l.ReservePriceCents, &l.EndsAt, &l.CurrentBidCents, &l.BidCount, &l.HighBidderID)
	l.Currency = strings.TrimSpace(l.Currency)
	return l, translate(err)
}

// CreateOffer inserts a pending offer. ErrConflict if the buyer already has one.
func CreateOffer(ctx context.Context, db DBTX, listingID, buyerID uuid.UUID, amountCents int64, currency, message string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, message)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, listingID, buyerID, amountCents, currency, message).Scan(&id)
	return id, translate(err)
}

// OfferRow is an offer with the parties needed to authorize changes.
type OfferRow struct {
	ID          uuid.UUID
	ListingID   uuid.UUID
	BuyerID     uuid.UUID
	AmountCents int64
	Currency    string
	Status      string
}

// LockOffer loads an offer with a row lock (use inside a tx).
func LockOffer(ctx context.Context, db DBTX, id uuid.UUID) (OfferRow, error) {
	var o OfferRow
	err := db.QueryRow(ctx,
		`SELECT id, listing_id, buyer_id, amount_cents, currency, status FROM offers WHERE id = $1 FOR UPDATE`, id).
		Scan(&o.ID, &o.ListingID, &o.BuyerID, &o.AmountCents, &o.Currency, &o.Status)
	o.Currency = strings.TrimSpace(o.Currency)
	return o, translate(err)
}

// SetOfferStatus records a decision on a pending offer.
func SetOfferStatus(ctx context.Context, db DBTX, id uuid.UUID, status string) error {
	_, err := db.Exec(ctx,
		`UPDATE offers SET status = $2, decided_at = now() WHERE id = $1 AND status = 'pending'`, id, status)
	return err
}

// DeclineOtherOffers declines every other pending offer on a listing.
func DeclineOtherOffers(ctx context.Context, db DBTX, listingID, keep uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE offers SET status = 'declined', decided_at = now()
		WHERE listing_id = $1 AND id <> $2 AND status = 'pending'`, listingID, keep)
	return err
}

const offerSelect = `
	SELECT o.id, o.listing_id, p.name, b.display_name, o.amount_cents, o.currency, o.message, o.status,
	       o.created_at, o.decided_at, d.id
	FROM offers o
	JOIN listings l ON l.id = o.listing_id
	JOIN products p ON p.id = l.product_id
	JOIN users b ON b.id = o.buyer_id
	LEFT JOIN deals d ON d.offer_id = o.id`

func scanOffers(ctx context.Context, db DBTX, sql string, args ...any) ([]models.Offer, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Offer{}
	for rows.Next() {
		var o models.Offer
		if err := rows.Scan(&o.ID, &o.ListingID, &o.ProductName, &o.BuyerName, &o.AmountCents, &o.Currency,
			&o.Message, &o.Status, &o.CreatedAt, &o.DecidedAt, &o.DealID); err != nil {
			return nil, err
		}
		o.Currency = strings.TrimSpace(o.Currency)
		out = append(out, o)
	}
	return out, rows.Err()
}

// OffersByBuyer lists a buyer's offers, newest first.
func OffersByBuyer(ctx context.Context, db DBTX, buyerID uuid.UUID) ([]models.Offer, error) {
	// The buyer sees the listing's name only once its NDA lets them.
	sql := strings.Replace(offerSelect, "p.name", listingNameSQL("$1"), 1)
	return scanOffers(ctx, db, sql+` WHERE o.buyer_id = $1 ORDER BY o.created_at DESC LIMIT 100`, buyerID)
}

// OffersForSeller lists offers on the seller's listings: open ones first,
// then newest first.
func OffersForSeller(ctx context.Context, db DBTX, sellerID uuid.UUID) ([]models.ReceivedOffer, error) {
	rows, err := db.Query(ctx, `
		SELECT o.id, o.listing_id, p.name, b.display_name, o.amount_cents, o.currency, o.message, o.status,
		       o.created_at, o.decided_at, d.id, p.id, l.asking_price_cents, l.status,
		       COALESCE(l.support_days, 0), COALESCE(l.non_compete_months, 0)
		FROM offers o
		JOIN listings l ON l.id = o.listing_id
		JOIN products p ON p.id = l.product_id
		JOIN users b ON b.id = o.buyer_id
		LEFT JOIN deals d ON d.offer_id = o.id
		WHERE p.owner_id = $1
		ORDER BY (o.status = 'pending') DESC, o.created_at DESC
		LIMIT 200`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ReceivedOffer{}
	for rows.Next() {
		var o models.ReceivedOffer
		if err := rows.Scan(&o.ID, &o.ListingID, &o.ProductName, &o.BuyerName, &o.AmountCents, &o.Currency,
			&o.Message, &o.Status, &o.CreatedAt, &o.DecidedAt, &o.DealID, &o.ProductID, &o.AskingPriceCents,
			&o.ListingStatus, &o.SupportDays, &o.NonCompeteMonths); err != nil {
			return nil, err
		}
		o.Currency = strings.TrimSpace(o.Currency)
		out = append(out, o)
	}
	return out, rows.Err()
}

// PendingOffersForListing lists open offers on a listing, highest first.
func PendingOffersForListing(ctx context.Context, db DBTX, listingID uuid.UUID) ([]models.Offer, error) {
	return scanOffers(ctx, db,
		offerSelect+` WHERE o.listing_id = $1 AND o.status = 'pending' ORDER BY o.amount_cents DESC, o.created_at`,
		listingID)
}
