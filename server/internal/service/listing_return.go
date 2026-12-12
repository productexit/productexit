package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// closedAccountRemovalReason is stored on a listing removed because its
// seller's account no longer exists.
const closedAccountRemovalReason = "The seller's account was closed."

// returnListing takes a listing off a deal that ended without a sale, with the
// deal locked and already closed. A fixed-price listing goes back on the market
// with its paused offers and watchers told; an auction that already ran can't,
// so it ends again for the seller to relist. A suspended or deleted seller's
// listing is removed instead. It returns the listing's new status. Every path
// that puts a listing back after a deal must use it.
func returnListing(ctx context.Context, tx pgx.Tx, d models.Deal) (string, error) {
	gone, err := removeIfSellerGone(ctx, tx, d.ListingID)
	if err != nil {
		return "", err
	}
	if gone {
		return models.ListingRemoved, nil
	}
	listing, err := repos.LockListing(ctx, tx, d.ListingID)
	if err != nil {
		return "", err
	}
	next := models.ListingPublished
	if listing.ListingType == models.ListingTypeAuction {
		next = models.ListingEnded
	}
	if err := repos.SetListingStatus(ctx, tx, d.ListingID, next); err != nil {
		return "", err
	}
	if err := boostsFollowListing(ctx, tx, d.ListingID, next); err != nil {
		return "", err
	}
	if err := repos.ResumePausedOffers(ctx, tx, d.ListingID); err != nil {
		return "", err
	}
	if next == models.ListingPublished {
		if err := notifyWatchers(ctx, tx, d.ListingID, WatchPublished, "", "published:"+d.ID.String()); err != nil {
			return "", err
		}
	}
	return next, nil
}

// removeIfSellerGone removes a listing whose deal just ended when its seller is
// suspended or deleted, and reports whether it must stay off the market. A
// suspension leaves a listing alone while its deal is past signing or disputed
// (suspendMarketActivity), so this finishes that removal, with the same marker
// for reinstatement.
func removeIfSellerGone(ctx context.Context, tx pgx.Tx, listingID uuid.UUID) (bool, error) {
	// The listing is locked before the account is read, so a suspension running
	// now either has committed or still has to look at this listing.
	l, err := repos.LockListingModeration(ctx, tx, listingID)
	if err != nil {
		return false, err
	}
	suspended, deleted, err := repos.AccountStanding(ctx, tx, l.SellerID)
	if err != nil || (!suspended && !deleted) {
		return false, err
	}
	switch l.Status {
	case models.ListingPendingReview, models.ListingPublished, models.ListingUnderOffer, models.ListingEnded:
	default:
		return true, nil // already off the market
	}
	reason := suspensionRemovalReason
	if !suspended {
		reason = closedAccountRemovalReason
	}
	return true, removeListingTx(ctx, tx, uuid.Nil, l, RemoveListingInput{Reason: reason, Force: true}, suspended)
}
