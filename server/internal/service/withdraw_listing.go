package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// WithdrawListing takes the owner's live listing off the market and makes it a
// draft again, keeping a plan already paid for. Pending offers are declined.
// Once a buyer is committed (a deal, or a bid in an auction) it is refused.
func (s *StudioService) WithdrawListing(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		owner, _, err := repos.LockProductOwner(ctx, tx, productID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
			return errProductNotFound
		}
		if err != nil {
			return err
		}
		current, err := repos.CurrentListing(ctx, tx, productID, false)
		if err != nil && !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		if err != nil {
			return errListingNotLive
		}
		l, err := repos.LockListing(ctx, tx, current.ID)
		if err != nil {
			return err
		}
		switch {
		case l.Status == models.ListingUnderOffer:
			return apierr.Conflict("This listing has a deal in progress. End the deal before you withdraw the listing.")
		case l.Status != models.ListingPublished:
			return errListingNotLive
		case l.ListingType == models.ListingTypeAuction && l.BidCount > 0:
			return apierr.Conflict("This auction has bids, so it runs until it ends. If it ends without a sale, you can relist it as a draft then.")
		}
		return withdrawListingTx(ctx, tx, l)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

var errListingNotLive = apierr.Conflict("Only a listing that is live can be withdrawn.")

// declineOpenOffers declines everything still open on a listing the seller is
// taking off the market, and tells the buyers.
func declineOpenOffers(ctx context.Context, tx pgx.Tx, l repos.ListingForOffer) (int, error) {
	declined, err := repos.DeclinePendingOffers(ctx, tx, l.ID)
	if err != nil {
		return 0, err
	}
	for _, o := range declined {
		if err := notifyOffer(ctx, tx, offerEvent{
			key: emailtpl.OfferDeclined, offerID: o.ID, listingID: l.ID, buyerID: o.BuyerID,
			sellerID: l.SellerID, amount: moneyIn(o.AmountCents, o.Currency),
		}); err != nil {
			return 0, err
		}
	}
	return len(declined), nil
}

// withdrawListingTx ends everything that depends on the listing being on sale.
func withdrawListingTx(ctx context.Context, tx pgx.Tx, l repos.ListingForOffer) error {
	declined, err := declineOpenOffers(ctx, tx, l)
	if err != nil {
		return err
	}
	if _, err := repos.EndListingPromotion(ctx, tx, l.ID, nil, "removed"); err != nil {
		return err
	}
	if err := boostsListingGone(ctx, tx, l.ID, boostCauseListingEnded); err != nil {
		return err
	}
	if err := listingToDraft(ctx, tx, l.ID, "listing withdrawn"); err != nil {
		return err
	}
	return repos.AddAudit(ctx, tx, l.SellerID, "listing.withdrawn", "listing", l.ID, map[string]any{"declinedOffers": declined})
}
