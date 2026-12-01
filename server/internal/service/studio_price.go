package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// LowerPriceInput is a seller's new, lower asking price for a live listing.
type LowerPriceInput struct {
	AskingPriceCents int64 `json:"askingPriceCents"`
	// Currency is optional; when given it must be the listing's own currency.
	Currency string `json:"currency"`
}

// checkPriceDrop applies the rules that need no database: the listing must be
// a live fixed-price one, the currency must match, and the price must fall.
func checkPriceDrop(l models.StudioListing, in LowerPriceInput) error {
	if l.ListingType == models.ListingTypeAuction {
		return apierr.New(409, "PRICE_LOCKED_AUCTION", "An auction's starting price and reserve can't be changed once it is live.")
	}
	if l.Status != models.ListingPublished {
		return apierr.New(409, "LISTING_NOT_LIVE", "You can only lower the price of a published listing.")
	}
	if cur := strings.ToUpper(strings.TrimSpace(in.Currency)); cur != "" && cur != strings.ToUpper(strings.TrimSpace(l.Currency)) {
		return apierr.New(422, "CURRENCY_MISMATCH", "The price must stay in the listing's currency ("+strings.TrimSpace(l.Currency)+").")
	}
	if in.AskingPriceCents <= 0 || in.AskingPriceCents > MaxPriceCents {
		return apierr.Validation("The new price is out of range.")
	}
	if in.AskingPriceCents >= l.AskingPriceCents {
		return apierr.New(422, "PRICE_NOT_LOWER", "The new price must be lower than the current asking price.")
	}
	return nil
}

// LowerPrice lowers a live fixed-price listing's asking price, records it in
// the audit log and tells everyone watching the listing, all in one transaction.
func (s *StudioService) LowerPrice(ctx context.Context, ownerID, productID uuid.UUID, in LowerPriceInput) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		l, err := repos.CurrentListing(ctx, tx, productID, true)
		if err != nil {
			return err
		}
		if err := checkPriceDrop(l, in); err != nil {
			return err
		}
		if err := repos.SetAskingPrice(ctx, tx, l.ID, in.AskingPriceCents); err != nil {
			return err
		}
		cur := strings.TrimSpace(l.Currency)
		if err := repos.AddAudit(ctx, tx, ownerID, "listing.price_lowered", "listing", l.ID, map[string]any{
			"productId": productID.String(), "fromCents": l.AskingPriceCents, "toCents": in.AskingPriceCents, "currency": cur,
		}); err != nil {
			return err
		}
		detail := moneyText(l.AskingPriceCents, cur) + " to " + moneyText(in.AskingPriceCents, cur)
		// The price is in the key so a later drop notifies again.
		return notifyWatchers(ctx, tx, l.ID, WatchPriceDrop, detail, fmt.Sprintf("price_drop:%d", in.AskingPriceCents))
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}
