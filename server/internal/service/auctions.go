package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// AuctionRules come from platform_settings.auction_rules.
type AuctionRules struct {
	MinIncrementCents int64 `json:"minIncrementCents"`
	MinIncrementBps   int64 `json:"minIncrementBps"`
	ExtendMinutes     int   `json:"extendMinutes"`
	DurationsDays     []int `json:"durationsDays"`
}

var defaultAuctionRules = AuctionRules{
	MinIncrementCents: 10_000, MinIncrementBps: 200, ExtendMinutes: 10, DurationsDays: []int{3, 5, 7, 10, 14, 30},
}

func loadAuctionRules(ctx context.Context, db repos.DBTX) (AuctionRules, error) {
	r := defaultAuctionRules
	if err := repos.GetSetting(ctx, db, "auction_rules", &r); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return r, fmt.Errorf("auction_rules: %w", err)
	}
	return r, nil
}

// MinIncrement is the smallest raise over currentCents: the larger of the
// flat minimum and a percentage of the current bid, rounded up to whole dollars.
func (r AuctionRules) MinIncrement(currentCents int64) int64 {
	pct := (currentCents*r.MinIncrementBps + 9_999) / 10_000
	pct = (pct + 99) / 100 * 100
	return max(r.MinIncrementCents, pct)
}

// MinNextBid is the lowest acceptable bid: the starting bid, or the current
// bid plus the minimum increment.
func (r AuctionRules) MinNextBid(startingCents int64, currentCents *int64, bidCount int) int64 {
	if bidCount == 0 || currentCents == nil {
		return startingCents
	}
	return *currentCents + r.MinIncrement(*currentCents)
}

// extendedEnd applies anti-sniping: a bid inside the final window pushes the
// end out so everyone gets a chance to respond.
func (r AuctionRules) extendedEnd(endsAt, now time.Time) time.Time {
	window := time.Duration(r.ExtendMinutes) * time.Minute
	if endsAt.Sub(now) < window {
		return now.Add(window)
	}
	return endsAt
}

// AuctionService places bids and closes auctions.
type AuctionService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewAuctionService creates an AuctionService.
func NewAuctionService(pool *pgxpool.Pool, logger *slog.Logger) *AuctionService {
	return &AuctionService{pool: pool, logger: logger}
}

// PlaceBid records a bid on an open auction. Everything is checked under a
// row lock on the listing, so bids are strictly increasing and none can land
// after the auction ends.
func (s *AuctionService) PlaceBid(ctx context.Context, bidderID, listingID uuid.UUID, amountCents int64) error {
	return s.PlaceBidIn(ctx, bidderID, listingID, amountCents, "")
}

// PlaceBidIn is PlaceBid with the currency the bidder names. Bids are in the
// listing currency, so a different currency is refused. An empty currency means the listing currency.
func (s *AuctionService) PlaceBidIn(ctx context.Context, bidderID, listingID uuid.UUID, amountCents int64, currency string) error {
	if err := requireVerifiedEmail(ctx, s.pool, bidderID); err != nil {
		return err
	}
	rules, err := loadAuctionRules(ctx, s.pool)
	if err != nil {
		return err
	}
	if amountCents <= 0 || amountCents > MaxPriceCents {
		return apierr.Validation("Bid must be between $1 and $100,000,000.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListing(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && models.ListingHidden(l.Status)) {
			return errListingNotFound
		}
		if err != nil {
			return err
		}
		if l.ListingType != models.ListingTypeAuction {
			return apierr.Conflict("This listing has a fixed price. Make an offer instead.")
		}
		if err := checkOfferCurrency(l.Currency, currency); err != nil {
			return err
		}
		if l.SellerID == bidderID {
			return apierr.Forbidden("You can't bid on your own auction.")
		}
		if err := requireNotBlocked(ctx, tx, bidderID, l.SellerID); err != nil {
			return err
		}
		// A winning bid opens a deal, so an ineligible bidder is refused now
		// instead of ending the auction unsold at close.
		if err := screenParty(ctx, tx, s.pool, bidderID, partyScreen{
			stage: stageBid, entityType: "listing", entityID: listingID, actor: &bidderID,
		}); err != nil {
			return err
		}
		if err := enforceBuyerRequirements(ctx, tx, bidderID, moneyIn(l.AskingPriceCents, l.Currency), l.RequireVerifiedIdentity, l.RequireProofOfFunds); err != nil {
			return err
		}
		if err := requireIdentityForAmount(ctx, tx, bidderID, amountCents, l.Currency); err != nil {
			return err
		}
		now := time.Now()
		if l.Status != models.ListingPublished || l.EndsAt == nil || !now.Before(*l.EndsAt) {
			return apierr.Conflict("This auction has ended.")
		}
		if minBid := rules.MinNextBid(l.AskingPriceCents, l.CurrentBidCents, l.BidCount); amountCents < minBid {
			return apierr.New(400, "BID_TOO_LOW", fmt.Sprintf("Bids must be at least %s.", moneyIn(minBid, l.Currency)))
		}
		id, err := repos.InsertBid(ctx, tx, listingID, bidderID, amountCents)
		if err != nil {
			return err
		}
		if err := repos.SetAuctionState(ctx, tx, listingID, amountCents, bidderID, rules.extendedEnd(*l.EndsAt, now)); err != nil {
			return err
		}
		// A linked second account is allowed through and flagged. See notePossibleShill.
		if err := notePossibleShill(ctx, tx, "bid.possible_shill", "bid", listingID, l.SellerID, bidderID,
			map[string]any{"bidId": id}); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, bidderID, "bid.placed", "listing", listingID,
			map[string]any{"bidId": id, "amountCents": amountCents}); err != nil {
			return err
		}
		return notifyBid(ctx, tx, bidEvent{
			bidID: id, listingID: listingID, sellerID: l.SellerID, amount: moneyIn(amountCents, l.Currency), bidCount: l.BidCount + 1,
			outbidUserID: l.HighBidderID, outbidCents: l.CurrentBidCents, bidderID: bidderID,
		})
	})
}

// bidEvent is a bid that was just placed, with whoever it outbid.
type bidEvent struct {
	bidID, listingID, sellerID, bidderID uuid.UUID
	amount                               amount // its currency is the listing's, and so outbidCents' too
	bidCount                             int
	outbidUserID                         *uuid.UUID // the previous leader, if someone else
	outbidCents                          *int64
}

// notifyBid tells the seller about a new bid and the previous leader that they
// were outbid. Both are queued with the bid, so a failed email never fails it.
func notifyBid(ctx context.Context, tx repos.DBTX, e bidEvent) error {
	amount := e.amount.String()
	sellerName, err := shownName(ctx, tx, e.listingID, e.sellerID)
	if err != nil {
		return err
	}
	if err := enqueue(ctx, tx, notice{
		userID: e.sellerID, key: emailtpl.BidReceived, dedupe: e.bidID.String(), path: listingPath(e.listingID),
		title: "New bid of " + amount, body: sellerName,
		data: map[string]string{"Listing": sellerName, "Amount": amount, "BidCount": strconv.Itoa(e.bidCount)},
	}); err != nil {
		return err
	}
	if e.outbidUserID == nil || *e.outbidUserID == e.bidderID || e.outbidCents == nil {
		return nil
	}
	// A confidential listing's name is only shown to bidders its NDA lets see it.
	name, err := shownName(ctx, tx, e.listingID, *e.outbidUserID)
	if err != nil {
		return err
	}
	return enqueue(ctx, tx, notice{
		userID: *e.outbidUserID, key: emailtpl.Outbid, dedupe: e.bidID.String(), path: listingPath(e.listingID),
		title: "You've been outbid on " + name, body: "The new highest bid is " + amount + ".",
		data: map[string]string{
			"Listing": name, "NewBid": amount, "YourBid": moneyIn(*e.outbidCents, e.amount.currency).String(),
		},
	})
}

// CloseDue closes every auction whose end time has passed. If the reserve
// was met, a deal opens with the highest bidder; otherwise the listing ends
// and the seller decides. Each auction closes in its own transaction, so one
// failure doesn't block the rest. Safe to run from several instances at once.
func (s *AuctionService) CloseDue(ctx context.Context) (int, error) {
	terms, err := loadDealTerms(ctx, s.pool)
	if err != nil {
		return 0, err
	}
	closed := 0
	var failed []uuid.UUID
	var firstErr error
	for ctx.Err() == nil {
		var id uuid.UUID
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			ids, err := repos.LockDueAuctions(ctx, tx, 1, failed)
			if err != nil || len(ids) == 0 {
				return err
			}
			id = ids[0]
			// A panic becomes an error, so this auction is skipped like any failure.
			return safego.Call(ctx, "close auction", func() error { return closeAuction(ctx, tx, terms, id, s.pool) })
		})
		switch {
		case err != nil && id == uuid.Nil:
			return closed, err // couldn't even query
		case err != nil:
			s.logger.ErrorContext(ctx, "close auction", "listing_id", id, "err", err)
			failed = append(failed, id)
			if firstErr == nil {
				firstErr = fmt.Errorf("close auction %s: %w", id, err)
			}
		case id == uuid.Nil:
			return closed, firstErr // nothing left to close
		default:
			closed++
		}
	}
	return closed, ctx.Err()
}

func closeAuction(ctx context.Context, tx pgx.Tx, terms dealTerms, listingID uuid.UUID, auditPool *pgxpool.Pool) error {
	l, err := repos.LockListing(ctx, tx, listingID)
	if err != nil {
		return err
	}
	reserveMet := l.BidCount > 0 && l.CurrentBidCents != nil && l.ReservePriceCents != nil &&
		*l.CurrentBidCents >= *l.ReservePriceCents
	if !reserveMet {
		if err := repos.SetListingStatus(ctx, tx, listingID, models.ListingEnded); err != nil {
			return err
		}
		if err := boostsFollowListing(ctx, tx, listingID, models.ListingEnded); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, l.SellerID, "auction.ended_unsold", "listing", listingID,
			map[string]any{"bidCount": l.BidCount, "highBidCents": l.CurrentBidCents}); err != nil {
			return err
		}
		summary := "No bids were placed."
		if l.BidCount > 0 && l.CurrentBidCents != nil {
			summary = "The highest bid was " + moneyIn(*l.CurrentBidCents, l.Currency).String() + "."
		}
		name, err := shownName(ctx, tx, listingID, l.SellerID)
		if err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: l.SellerID, key: emailtpl.AuctionReserveNotMet, dedupe: listingID.String(), path: "/studio/listings/" + l.ProductID.String(),
			title: "Your auction ended without a sale", body: name + ": the reserve wasn't met. " + summary,
			data: map[string]string{"Listing": name, "Summary": summary},
		})
	}
	top, err := repos.TopBid(ctx, tx, listingID)
	if err != nil {
		return err
	}
	dealID, err := openDeal(ctx, tx, terms, l, dealOrigin{
		buyerID: top.BidderID, amountCents: top.AmountCents, bidID: &top.ID, auditPool: auditPool,
	})
	if sanctionsRefusal(err) {
		// The deal transaction would roll the refusal back into a retry on every
		// closer pass. End the auction instead so it does not stay due forever.
		if err := repos.SetListingStatus(ctx, tx, listingID, models.ListingEnded); err != nil {
			return err
		}
		if err := boostsFollowListing(ctx, tx, listingID, models.ListingEnded); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, l.SellerID, "auction.ended_ineligible", "listing", listingID,
			map[string]any{"reason": CodeSanctionsCheckFailed})
	}
	if err != nil {
		return err
	}
	if err := repos.AddAudit(ctx, tx, top.BidderID, "auction.won", "deal", dealID,
		map[string]any{"bidId": top.ID, "amountCents": top.AmountCents, "feeBps": terms.forListing(l).feeBps}); err != nil {
		return err
	}
	amount := moneyIn(top.AmountCents, l.Currency).String()
	for _, side := range []struct {
		userID     uuid.UUID
		key, title string
	}{
		{top.BidderID, emailtpl.AuctionWon, "You won the auction with a bid of " + amount},
		{l.SellerID, emailtpl.AuctionEndedSeller, "Your auction sold for " + amount},
	} {
		name, err := shownName(ctx, tx, listingID, side.userID)
		if err != nil {
			return err
		}
		if err := enqueue(ctx, tx, notice{
			userID: side.userID, key: side.key, dedupe: dealID.String(), path: dealPath(dealID),
			title: side.title, body: name + ": review and sign the agreements to continue.",
			data: map[string]string{"Listing": name, "Amount": amount},
		}); err != nil {
			return err
		}
	}
	return nil
}

// RunCloser closes due auctions every interval until ctx is cancelled.
func (s *AuctionService) RunCloser(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("auction_closer", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "auction closer", func() {
				if n, err := s.CloseDue(ctx); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "close auctions", "err", err)
				} else if n > 0 {
					s.logger.InfoContext(ctx, "closed auctions", "count", n)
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

// auctionDetail builds the listing page's auction panel for a viewer.
func auctionDetail(ctx context.Context, db repos.DBTX, rules AuctionRules, d *models.ListingDetail, viewerID *uuid.UUID) error {
	a := d.Auction
	a.Open = d.Status == models.ListingPublished && a.EndsAt != nil && time.Now().Before(*a.EndsAt)
	a.MinNextBidCents = rules.MinNextBid(a.StartingBidCents, a.CurrentBidCents, a.BidCount)
	a.ViewerStatus = models.BidderNone

	bids, err := repos.ListingBids(ctx, db, d.ID, 20)
	if err != nil {
		return err
	}
	a.Bids = make([]models.BidView, 0, len(bids))
	for _, b := range bids {
		mine := viewerID != nil && b.BidderID == *viewerID
		a.Bids = append(a.Bids, models.BidView{
			Alias: fmt.Sprintf("Bidder %d", b.AliasNumber), AmountCents: b.AmountCents, CreatedAt: b.CreatedAt, IsViewer: mine,
		})
	}
	if viewerID == nil {
		return nil
	}
	if d.HighBidderID != nil && *d.HighBidderID == *viewerID {
		a.ViewerStatus = models.BidderLeading
		return nil
	}
	bid, err := repos.HasBidFrom(ctx, db, d.ID, *viewerID)
	if err != nil {
		return err
	}
	if bid {
		a.ViewerStatus = models.BidderOutbid
	}
	return nil
}

func validDuration(rules AuctionRules, days int) bool {
	return slices.Contains(rules.DurationsDays, days)
}

// formatUSD renders cents as whole dollars with separators: 1250000 → "$12,500".
func formatUSD(cents int64) string {
	out, rem := groupThousands(cents/100), cents%100
	if rem != 0 {
		return fmt.Sprintf("$%s.%02d", out, rem)
	}
	return "$" + out
}

// groupThousands writes a whole number with commas: 48,200.
func groupThousands(n int64) string {
	digits := fmt.Sprintf("%d", n)
	out := make([]byte, 0, len(digits)+len(digits)/3)
	for i, c := range []byte(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
