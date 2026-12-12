package repos

import (
	"context"

	"github.com/google/uuid"
)

// DealParties are the two sides of a deal and what an email about it needs.
type DealParties struct {
	DealID         uuid.UUID
	ListingID      uuid.UUID
	BuyerID        uuid.UUID
	SellerID       uuid.UUID
	BuyerName      string
	SellerName     string
	AmountCents    int64
	Currency       string // of AmountCents
	InspectionDays int
}

// GetDealParties loads the parties of a deal.
func GetDealParties(ctx context.Context, db DBTX, dealID uuid.UUID) (DealParties, error) {
	p := DealParties{DealID: dealID}
	err := db.QueryRow(ctx, `
		SELECT d.listing_id, d.buyer_id, d.seller_id, b.display_name, s.display_name, d.amount_cents, d.currency, d.inspection_days
		FROM deals d
		JOIN users b ON b.id = d.buyer_id
		JOIN users s ON s.id = d.seller_id
		WHERE d.id = $1`, dealID).
		Scan(&p.ListingID, &p.BuyerID, &p.SellerID, &p.BuyerName, &p.SellerName, &p.AmountCents, &p.Currency, &p.InspectionDays)
	return p, translate(err)
}
