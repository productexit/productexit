package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	maxInspectionDays  = 30 // Escrow.com caps the inspection period here
	minOfferExpiryDays = 1
	maxOfferExpiryDays = 30
	defaultOfferExpiry = 7
	defaultOfferRounds = 10
)

// offerExpiry reads the default offer lifetime (platform_settings.offer_default_expiry_days).
func offerExpiry(ctx context.Context, db repos.DBTX, days *int) (time.Time, error) {
	n := defaultOfferExpiry
	if err := repos.GetSetting(ctx, db, "offer_default_expiry_days", &n); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return time.Time{}, err
	}
	if days != nil {
		n = *days
	}
	if n < minOfferExpiryDays || n > maxOfferExpiryDays {
		return time.Time{}, apierr.Validation(fmt.Sprintf("An offer can stay open for %d to %d days.", minOfferExpiryDays, maxOfferExpiryDays))
	}
	return time.Now().Add(time.Duration(n) * 24 * time.Hour), nil
}

// lockListingAndOffer locks an offer's listing and then the offer. Every path
// that changes offers takes the listing first, because one decision can change
// the listing's other offers (accepting one declines the rest): locking an
// offer before its listing would deadlock with that. Deals come before both
// (deal, listing, offers), and Studio's product lock before the listing.
func lockListingAndOffer(ctx context.Context, tx pgx.Tx, offerID uuid.UUID) (repos.ListingForOffer, repos.OfferRow, error) {
	listingID, err := repos.OfferListingID(ctx, tx, offerID)
	if errors.Is(err, repos.ErrNotFound) {
		return repos.ListingForOffer{}, repos.OfferRow{}, errOfferNotFound
	}
	if err != nil {
		return repos.ListingForOffer{}, repos.OfferRow{}, err
	}
	listing, err := repos.LockListing(ctx, tx, listingID)
	if err != nil {
		return listing, repos.OfferRow{}, err
	}
	offer, err := repos.LockOffer(ctx, tx, offerID)
	if errors.Is(err, repos.ErrNotFound) {
		return listing, offer, errOfferNotFound
	}
	return listing, offer, err
}

// lockParty locks an offer and its listing for a decision by one side of the
// negotiation. It returns which side the actor is. Only the side that did not
// make the pending proposal can answer it.
func lockParty(ctx context.Context, tx pgx.Tx, actorID, offerID uuid.UUID) (repos.ListingForOffer, repos.OfferRow, string, error) {
	listing, offer, err := lockListingAndOffer(ctx, tx, offerID)
	if err != nil {
		return listing, offer, "", err
	}
	role := ""
	switch actorID {
	case listing.SellerID:
		role = "seller"
	case offer.BuyerID:
		role = "buyer"
	default:
		return listing, offer, "", errOfferNotFound // non-parties can't learn it exists
	}
	if offer.Status != models.OfferPending {
		return listing, offer, role, apierr.Conflict("This offer has already been decided.")
	}
	if offer.PausedAt == nil && offer.ExpiresAt != nil && offer.ExpiresAt.Before(time.Now()) {
		return listing, offer, role, apierr.Conflict("This offer has expired.")
	}
	if offer.ProposedBy == role {
		other := "the seller"
		if role == "seller" {
			other = "the buyer"
		}
		return listing, offer, role, apierr.Conflict("You're waiting for " + other + " to respond to this offer.")
	}
	return listing, offer, role, nil
}

// negotiable reports whether a listing can have its offers answered: live, or
// an auction that ended without a sale (the seller counters the high bidder).
func negotiable(l repos.ListingForOffer) bool {
	return l.Status == models.ListingPublished || (l.Status == models.ListingEnded && l.ListingType == models.ListingTypeAuction)
}

// CounterInput is a counter-offer.
type CounterInput struct {
	AmountCents    int64  `json:"amountCents"`
	InspectionDays *int   `json:"inspectionDays"`
	SupportDays    *int   `json:"supportDays"`
	Message        string `json:"message"`
	TermsNote      string `json:"termsNote"`
	ExpiresInDays  *int   `json:"expiresInDays"`
}

// validateCounter checks the terms of a counter-offer on a listing of assetType.
func validateCounter(ctx context.Context, db repos.DBTX, assetType string, in *CounterInput) error {
	if in.AmountCents <= 0 || in.AmountCents > MaxPriceCents {
		return apierr.Validation("The amount must be between $1 and $100,000,000.")
	}
	in.Message, in.TermsNote = strings.TrimSpace(in.Message), strings.TrimSpace(in.TermsNote)
	if err := checkLen("Message", in.Message, 0, 2000); err != nil {
		return err
	}
	if err := checkLen("Terms note", in.TermsNote, 0, 2000); err != nil {
		return err
	}
	if err := requireCleanText(in.Message, in.TermsNote); err != nil {
		return err
	}
	if in.InspectionDays != nil {
		// The default is also the shortest period the parties can agree.
		min, err := defaultInspectionDays(ctx, db, assetType)
		if err != nil {
			return err
		}
		if *in.InspectionDays < min || *in.InspectionDays > maxInspectionDays {
			if isChannel(assetType) {
				return apierr.Validation(fmt.Sprintf("The inspection period for a channel must be %d to %d days, because YouTube makes a new owner wait 7 days before they can become the primary owner.", min, maxInspectionDays))
			}
			return apierr.Validation(fmt.Sprintf("The inspection period must be %d to %d days.", min, maxInspectionDays))
		}
	}
	if in.SupportDays != nil && (*in.SupportDays < 0 || *in.SupportDays > 365) {
		return apierr.Validation("Post-sale support must be 0 to 365 days.")
	}
	return nil
}

func maxRounds(ctx context.Context, db repos.DBTX) (int, error) {
	n := defaultOfferRounds
	if err := repos.GetSetting(ctx, db, "offer_max_rounds", &n); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return 0, err
	}
	return n, nil
}

// Counter answers a pending offer with a different price or terms. The seller
// counters a buyer's offer; the buyer counters a seller's counter. The old row
// becomes "countered" and a new pending row, proposed by the caller, takes its
// place in the thread.
func (s *OfferService) Counter(ctx context.Context, actorID, offerID uuid.UUID, in CounterInput) (models.OfferRef, error) {
	if err := requireVerifiedEmail(ctx, s.pool, actorID); err != nil {
		return models.OfferRef{}, err
	}
	var ref models.OfferRef
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, offer, role, err := lockParty(ctx, tx, actorID, offerID)
		if err != nil {
			return err
		}
		if err := requireNotBlocked(ctx, tx, offer.BuyerID, listing.SellerID); err != nil {
			return err
		}
		if listing.ListingType == models.ListingTypeAuction && listing.Status == models.ListingPublished {
			return apierr.Conflict("Counter-offers aren't available while an auction is live.")
		}
		if err := screenParty(ctx, tx, s.pool, actorID, partyScreen{
			stage: stageCounter, entityType: "offer", entityID: offerID, actor: &actorID,
		}); err != nil {
			return err
		}
		if !negotiable(listing) {
			return apierr.Conflict("This listing isn't accepting offers right now.")
		}
		if err := validateCounter(ctx, tx, listing.AssetType, &in); err != nil {
			return err
		}
		if role == "buyer" {
			if err := requireIdentityForAmount(ctx, tx, actorID, in.AmountCents, offer.Currency); err != nil {
				return err
			}
		}
		limit, err := maxRounds(ctx, tx)
		if err != nil {
			return err
		}
		rounds, err := repos.ThreadRounds(ctx, tx, offer.ThreadID)
		if err != nil {
			return err
		}
		if rounds >= limit {
			return apierr.Conflict(fmt.Sprintf("This negotiation has reached its limit of %d rounds. Accept or decline the current offer.", limit))
		}
		expires, err := offerExpiry(ctx, tx, in.ExpiresInDays)
		if err != nil {
			return err
		}
		if err := repos.SetOfferStatus(ctx, tx, offer.ID, models.OfferCountered); err != nil {
			return err
		}
		id, err := repos.CreateOffer(ctx, tx, repos.NewOffer{
			ListingID: offer.ListingID, BuyerID: offer.BuyerID, ParentID: offer.ID, ThreadID: offer.ThreadID, ProposedBy: role,
			AmountCents: in.AmountCents, Currency: offer.Currency, Message: in.Message, TermsNote: in.TermsNote,
			ExpiresAt: expires, InspectionDays: in.InspectionDays, SupportDays: in.SupportDays, SaleType: offer.SaleType,
		})
		if err != nil {
			return err
		}
		ref = models.OfferRef{ID: id, AmountCents: in.AmountCents, CreatedAt: time.Now(), ProposedBy: role,
			Awaiting: map[string]string{"seller": "buyer", "buyer": "seller"}[role], Round: rounds + 1}
		if err := repos.AddAudit(ctx, tx, actorID, "offer.countered", "offer", id,
			map[string]any{"from": offer.ID, "by": role, "amountCents": in.AmountCents, "round": rounds + 1}); err != nil {
			return err
		}
		return notifyCounter(ctx, tx, counterEvent{
			key: emailtpl.OfferCountered, offerID: id, listingID: listing.ID, buyerID: offer.BuyerID, sellerID: listing.SellerID,
			to: map[string]string{"seller": "buyer", "buyer": "seller"}[role], amount: moneyIn(in.AmountCents, offer.Currency), message: in.Message, expires: expires,
		})
	})
	return ref, err
}

// CounterHighBid lets the seller of an auction that ended without a sale make
// the top bidder a counter-offer, which starts an offer thread.
func (s *OfferService) CounterHighBid(ctx context.Context, sellerID, productID uuid.UUID, in CounterInput) (models.OfferRef, error) {
	if err := requireVerifiedEmail(ctx, s.pool, sellerID); err != nil {
		return models.OfferRef{}, err
	}
	var ref models.OfferRef
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, err := lockEndedAuction(ctx, tx, sellerID, productID)
		if err != nil {
			return err
		}
		if listing.BidCount == 0 {
			return apierr.Conflict("This auction ended with no bids, so there is nobody to counter.")
		}
		if err := screenParty(ctx, tx, s.pool, sellerID, partyScreen{
			stage: stageCounter, entityType: "listing", entityID: listing.ID, actor: &sellerID,
		}); err != nil {
			return err
		}
		if err := validateCounter(ctx, tx, listing.AssetType, &in); err != nil {
			return err
		}
		top, err := repos.TopBid(ctx, tx, listing.ID)
		if err != nil {
			return err
		}
		if err := requireNotBlocked(ctx, tx, top.BidderID, sellerID); err != nil {
			return err
		}
		expires, err := offerExpiry(ctx, tx, in.ExpiresInDays)
		if err != nil {
			return err
		}
		id, err := repos.CreateOffer(ctx, tx, repos.NewOffer{
			ListingID: listing.ID, BuyerID: top.BidderID, ProposedBy: "seller", AmountCents: in.AmountCents,
			Currency: listing.Currency, Message: in.Message, TermsNote: in.TermsNote, ExpiresAt: expires,
			InspectionDays: in.InspectionDays, SupportDays: in.SupportDays, SaleType: saleTypeWithoutOffer(listing.SaleTypes),
		})
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("The high bidder already has an open offer on this listing.")
		}
		if err != nil {
			return err
		}
		ref = models.OfferRef{ID: id, AmountCents: in.AmountCents, CreatedAt: time.Now(), ProposedBy: "seller", Awaiting: "buyer", Round: 1}
		if err := repos.AddAudit(ctx, tx, sellerID, "auction.high_bid_countered", "offer", id,
			map[string]any{"bidId": top.ID, "highBidCents": top.AmountCents, "amountCents": in.AmountCents}); err != nil {
			return err
		}
		return notifyCounter(ctx, tx, counterEvent{
			key: emailtpl.OfferCountered, offerID: id, listingID: listing.ID, buyerID: top.BidderID, sellerID: sellerID,
			to: "buyer", amount: moneyIn(in.AmountCents, listing.Currency), message: in.Message, expires: expires,
		})
	})
	return ref, err
}

// counterEvent is something that happened to an offer thread, told to one side.
type counterEvent struct {
	key                string
	offerID, listingID uuid.UUID
	buyerID, sellerID  uuid.UUID
	to                 string // buyer | seller
	amount             amount
	message            string
	expires            time.Time
	dealID             uuid.UUID
}

// notifyCounter queues the email and bell entry for a counter-offer event.
func notifyCounter(ctx context.Context, tx repos.DBTX, e counterEvent) error {
	buyer, err := repos.GetUserByID(ctx, tx, e.buyerID)
	if err != nil {
		return err
	}
	seller, err := repos.GetUserByID(ctx, tx, e.sellerID)
	if err != nil {
		return err
	}
	amount := e.amount.String()
	n := notice{key: e.key, dedupe: e.offerID.String() + ":" + e.to}
	data := map[string]string{"Amount": amount}
	if e.to == "seller" {
		n.userID, n.path = e.sellerID, "/studio/offers"
	} else {
		n.userID, n.path = e.buyerID, listingPath(e.listingID)
	}
	switch e.key {
	case emailtpl.OfferCountered:
		from := "The seller"
		if e.to == "seller" {
			from = "The buyer"
		}
		data["From"] = from
		data["Message"] = e.message
		if e.message == "" {
			data["Message"] = "No message."
		}
		data["Expires"] = e.expires.UTC().Format("January 2, 2006")
		n.title = from + " countered with " + amount
		n.body = plainPreview(e.message, 140)
	case emailtpl.CounterAccepted, emailtpl.LOIOpened:
		data["Buyer"] = buyer.DisplayName
		n.path = dealPath(e.dealID)
		n.title = buyer.DisplayName + " accepted your counter-offer of " + amount
		n.body = "A deal room is open. Sign the agreements to continue."
		if e.key == emailtpl.LOIOpened {
			n.title = buyer.DisplayName + " accepted your counter-offer of " + amount
			n.body = "A deal room is open. Sign the letter of intent to start due diligence."
			data["Next"] = "Sign the letter of intent."
			data["Other"] = buyer.DisplayName
		}
	case emailtpl.CounterDeclined:
		data["Buyer"] = buyer.DisplayName
		n.title = buyer.DisplayName + " declined your counter-offer of " + amount
	case emailtpl.OfferExpired:
		n.title = "The " + amount + " offer expired"
	default:
		return fmt.Errorf("notifyCounter: unexpected template %q", e.key)
	}
	_ = seller
	name, err := shownName(ctx, tx, e.listingID, n.userID)
	if err != nil {
		return err
	}
	data["Listing"] = name
	n.data = data
	if n.body == "" {
		n.body = name
	}
	return enqueue(ctx, tx, n)
}

// ExpireDue marks open offers past their expiry as expired and tells both
// sides. Every instance can run it: an offer whose listing is locked is skipped
// until the next pass. Each offer expires in its own transaction, so a failure
// is recorded and the offers behind it still expire.
func (s *OfferService) ExpireDue(ctx context.Context) (int, error) {
	expired := 0
	var tried []uuid.UUID
	var firstErr error
	for ctx.Err() == nil {
		var id uuid.UUID
		done := false
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			offerID, listingID, err := repos.DueOffer(ctx, tx, tried)
			if errors.Is(err, repos.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			id = offerID
			return safego.Call(ctx, "expire offer", func() error {
				var err error
				done, err = expireOffer(ctx, tx, id, listingID)
				return err
			})
		})
		switch {
		case err != nil && id == uuid.Nil:
			return expired, errors.Join(firstErr, err) // couldn't even query
		case err != nil:
			slog.ErrorContext(ctx, "expire offer", "offer_id", id, "err", err)
			if firstErr == nil {
				firstErr = fmt.Errorf("expire offer %s: %w", id, err)
			}
		case id == uuid.Nil:
			return expired, firstErr // nothing left to expire
		case done:
			expired++
		}
		tried = append(tried, id)
	}
	return expired, errors.Join(firstErr, ctx.Err())
}

// expireOffer expires one offer whose listing is locked. It reports false when
// the offer was decided meanwhile.
func expireOffer(ctx context.Context, tx pgx.Tx, offerID, listingID uuid.UUID) (bool, error) {
	o, err := repos.ExpireOffer(ctx, tx, offerID)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	listing, err := repos.LockListing(ctx, tx, listingID)
	if err != nil {
		return false, err
	}
	if err := repos.AddSystemAudit(ctx, tx, "offer.expired", "offer", o.ID, map[string]any{"amountCents": o.AmountCents}); err != nil {
		return false, err
	}
	for _, to := range []string{"buyer", "seller"} {
		if err := notifyCounter(ctx, tx, counterEvent{
			key: emailtpl.OfferExpired, offerID: o.ID, listingID: o.ListingID, buyerID: o.BuyerID, sellerID: listing.SellerID,
			to: to, amount: moneyIn(o.AmountCents, o.Currency),
		}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// RunExpirer expires overdue offers until ctx is cancelled.
func (s *OfferService) RunExpirer(ctx context.Context, logger *slog.Logger, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("offer_expirer", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "offer expirer", func() {
				n, err := s.ExpireDue(ctx)
				if err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					logger.ErrorContext(ctx, "expire offers", "err", err)
				}
				if n > 0 {
					logger.InfoContext(ctx, "expired offers", "count", n)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
