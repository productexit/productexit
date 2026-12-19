package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// suspensionRemovalReason is stored on listings a suspension removes. Staff
// see it; the seller already has the suspension email.
const suspensionRemovalReason = "The seller's account was suspended."

// partySuspendedFlag is the system listing flag for a deal a suspension left
// open. It counts in the admin queues' open flags.
const partySuspendedFlag = "party_suspended"

// suspensionCleanup is what suspending an account did to its market activity.
type suspensionCleanup struct {
	RemovedListings int `json:"removedListings"`
	CancelledDeals  int `json:"cancelledDeals"`
	WithdrawnOffers int `json:"withdrawnOffers"`
	VoidedAuctions  int `json:"voidedAuctions"`
	FlaggedDeals    int `json:"flaggedDeals"`
}

func (c suspensionCleanup) audit() map[string]any {
	return map[string]any{
		"removedListings": c.RemovedListings, "cancelledDeals": c.CancelledDeals,
		"withdrawnOffers": c.WithdrawnOffers, "voidedAuctions": c.VoidedAuctions, "flaggedDeals": c.FlaggedDeals,
	}
}

// suspendMarketActivity takes a suspended account out of the market, inside
// the suspension's transaction, after repos.LockMarketActivity:
//
//   - As seller: every published, in-review, ended or under-offer listing is
//     removed through the RemoveListing rules (offers declined, bids voided and
//     live-auction bidders emailed) and marked as removed by the suspension.
//     A deal before funding (loi, due_diligence, awaiting_signatures) is
//     cancelled with it; a listing whose deal is further along stays as it is.
//   - As buyer: the pending row of each negotiation is withdrawn (the seller
//     gets offer_withdrawn), and their bids on live auctions are voided, with
//     each auction's high bid rebuilt from the rest (the seller gets bids_voided).
//   - Every deal still open afterwards, on either side, is left alone (money
//     may be at Escrow.com) and flagged party_suspended for staff, who handle
//     it through disputes.
func suspendMarketActivity(ctx context.Context, tx pgx.Tx, actorID, userID uuid.UUID) (suspensionCleanup, error) {
	var c suspensionCleanup
	listings, err := repos.SellerMarketListings(ctx, tx, userID)
	if err != nil {
		return c, err
	}
	for _, sl := range listings {
		if sl.Status == models.ListingUnderOffer {
			_, status, err := repos.ActiveDealOnListing(ctx, tx, sl.ID)
			switch {
			case err == nil && !dealCancellableOnRemoval(status):
				continue // flagged below with the other open deals
			case err == nil:
				c.CancelledDeals++
			case !errors.Is(err, repos.ErrNotFound):
				return c, err
			}
		}
		l, err := repos.LockListingModeration(ctx, tx, sl.ID)
		if err != nil {
			return c, err
		}
		if err := removeListingTx(ctx, tx, actorID, l, RemoveListingInput{Reason: suspensionRemovalReason, Force: true}, true); err != nil {
			return c, err
		}
		c.RemovedListings++
	}

	offers, err := repos.PendingOffersByBuyer(ctx, tx, userID)
	if err != nil {
		return c, err
	}
	for _, o := range offers {
		listing, locked, err := lockListingAndOffer(ctx, tx, o.ID)
		if err != nil {
			return c, err
		}
		if locked.Status != models.OfferPending {
			continue // decided before the listing was locked
		}
		if err := repos.SetOfferStatus(ctx, tx, o.ID, models.OfferWithdrawn); err != nil {
			return c, err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "offer.withdrawn", "offer", o.ID, map[string]any{"bySuspension": true}); err != nil {
			return c, err
		}
		if err := notifyOffer(ctx, tx, offerEvent{
			key: emailtpl.OfferWithdrawn, offerID: o.ID, listingID: o.ListingID, buyerID: userID,
			sellerID: listing.SellerID, amount: moneyIn(o.AmountCents, o.Currency),
		}); err != nil {
			return c, err
		}
		c.WithdrawnOffers++
	}

	auctions, err := repos.LiveAuctionsBidOnBy(ctx, tx, userID)
	if err != nil {
		return c, err
	}
	for _, listingID := range auctions {
		n, err := repos.VoidBidderBids(ctx, tx, listingID, userID, repos.BidVoidBidderSuspended)
		if err != nil {
			return c, err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "bid.voided", "listing", listingID, map[string]any{
			"bidderId": userID, "bids": n, "reason": repos.BidVoidBidderSuspended,
		}); err != nil {
			return c, err
		}
		if err := notifyBidsVoided(ctx, tx, listingID); err != nil {
			return c, err
		}
		c.VoidedAuctions++
	}

	deals, err := repos.OpenDealsOfUser(ctx, tx, userID)
	if err != nil {
		return c, err
	}
	for _, d := range deals {
		detail := "The " + d.Role + "'s account was suspended. Deal " + d.ID.String() + " (" + d.Status +
			") was left open: contact the other party and handle it through disputes."
		if _, err := repos.InsertListingFlag(ctx, tx, d.ListingID, "system", partySuspendedFlag, detail, nil); err != nil {
			return c, err
		}
		c.FlaggedDeals++
	}
	return c, nil
}

// notifyBidsVoided tells the seller that a bidder's bids no longer stand and
// what the auction's high bid is now.
func notifyBidsVoided(ctx context.Context, tx repos.DBTX, listingID uuid.UUID) error {
	l, err := repos.LockListing(ctx, tx, listingID)
	if err != nil {
		return err
	}
	summary := "There are no bids now."
	if l.CurrentBidCents != nil && l.BidCount > 0 {
		summary = "The highest bid is now " + moneyIn(*l.CurrentBidCents, l.Currency).String() + "."
	}
	name, err := shownName(ctx, tx, listingID, l.SellerID)
	if err != nil {
		return err
	}
	return enqueue(ctx, tx, notice{
		userID: l.SellerID, key: emailtpl.BidsVoided, dedupe: listingID.String() + eventSuffix(),
		path: listingPath(listingID), title: "Bids on " + name + " were cancelled", body: summary,
		data: map[string]string{"Listing": name, "Summary": summary},
	})
}

// restoreSuspensionRemovals returns the listings a suspension removed (and
// that are still removed) to draft, exactly as an admin restore would. The
// seller publishes them again, so readiness and review run afresh; nothing is
// republished, and voided bids, withdrawn offers and cancelled deals stay so.
func restoreSuspensionRemovals(ctx context.Context, tx pgx.Tx, actorID, userID uuid.UUID) (int, error) {
	ids, err := repos.SuspensionRemovedListings(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		l, err := repos.LockListingModeration(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if err := repos.MarkListingRestored(ctx, tx, id); err != nil {
			return 0, err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "listing.restored", "listing", id, map[string]any{"viaReinstatement": true}); err != nil {
			return 0, err
		}
		if err := enqueue(ctx, tx, notice{
			userID: l.SellerID, key: emailtpl.ListingRestored, dedupe: id.String() + eventSuffix(),
			path: studioListingPath(l.ProductID), title: l.ProductName + " was restored", body: "It is a draft again.",
			data: map[string]string{"Listing": l.ProductName},
		}); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}
