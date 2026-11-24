package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/emailtpl"
	"github.com/sellbility/sellbility/server/internal/mailer"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/repos"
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
	pool      *pgxpool.Pool
	logger    *slog.Logger
	mailer    *mailer.Mailer
	webOrigin string
}

// WithMailer lets the service email outbid bidders. webOrigin is the public
// site address used for links in those emails.
func (s *AuctionService) WithMailer(m *mailer.Mailer, webOrigin string) *AuctionService {
	s.mailer = m
	s.webOrigin = strings.TrimRight(webOrigin, "/")
	return s
}

// NewAuctionService creates an AuctionService.
func NewAuctionService(pool *pgxpool.Pool, logger *slog.Logger) *AuctionService {
	return &AuctionService{pool: pool, logger: logger}
}

// PlaceBid records a bid on an open auction. Everything is checked under a
// row lock on the listing, so bids are strictly increasing and none can land
// after the auction ends.
func (s *AuctionService) PlaceBid(ctx context.Context, bidderID, listingID uuid.UUID, amountCents int64) error {
	rules, err := loadAuctionRules(ctx, s.pool)
	if err != nil {
		return err
	}
	if amountCents <= 0 || amountCents > MaxPriceCents {
		return apierr.Validation("Bid must be between $1 and $100,000,000.")
	}
	var outbid *outbidNotice
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		outbid = nil
		l, err := repos.LockListing(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && l.Status == models.ListingDraft) {
			return errListingNotFound
		}
		if err != nil {
			return err
		}
		if l.ListingType != models.ListingTypeAuction {
			return apierr.Conflict("This listing has a fixed price. Make an offer instead.")
		}
		if l.SellerID == bidderID {
			return apierr.Forbidden("You can't bid on your own auction.")
		}
		now := time.Now()
		if l.Status != models.ListingPublished || l.EndsAt == nil || !now.Before(*l.EndsAt) {
			return apierr.Conflict("This auction has ended.")
		}
		if minBid := rules.MinNextBid(l.AskingPriceCents, l.CurrentBidCents, l.BidCount); amountCents < minBid {
			return apierr.New(400, "BID_TOO_LOW", fmt.Sprintf("Bids must be at least %s.", formatUSD(minBid)))
		}
		id, err := repos.InsertBid(ctx, tx, listingID, bidderID, amountCents)
		if err != nil {
			return err
		}
		if err := repos.SetAuctionState(ctx, tx, listingID, amountCents, bidderID, rules.extendedEnd(*l.EndsAt, now)); err != nil {
			return err
		}
		if l.HighBidderID != nil && *l.HighBidderID != bidderID && l.CurrentBidCents != nil {
			outbid = &outbidNotice{
				userID: *l.HighBidderID, listingID: listingID, listing: l.ProductName,
				newCents: amountCents, oldCents: *l.CurrentBidCents,
			}
		}
		return repos.AddAudit(ctx, tx, bidderID, "bid.placed", "listing", listingID,
			map[string]any{"bidId": id, "amountCents": amountCents})
	})
	if err != nil {
		return err
	}
	if outbid != nil {
		s.notifyOutbid(ctx, *outbid)
	}
	return nil
}

type outbidNotice struct {
	userID, listingID uuid.UUID
	listing           string
	newCents          int64
	oldCents          int64
}

// notifyOutbid emails the bidder who lost the lead. The bid is already saved,
// so a failure is logged and never returned to the new bidder.
func (s *AuctionService) notifyOutbid(ctx context.Context, n outbidNotice) {
	if s.mailer == nil {
		return
	}
	// The request may end as soon as the handler returns; don't cancel the send with it.
	ctx = context.WithoutCancel(ctx)
	user, err := repos.GetUserByID(ctx, s.pool, n.userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "outbid email: load user", "user_id", n.userID, "err", err)
		return
	}
	if prefs, err := repos.GetAccountSettings(ctx, s.pool, n.userID); err == nil && !prefs.NotifyBids {
		return
	}
	// A confidential listing's name is only shown to bidders its NDA lets see it.
	if name, err := repos.ListingNameFor(ctx, s.pool, n.listingID, n.userID); err == nil {
		n.listing = name
	}
	subject, body, err := renderEmail(ctx, s.pool, emailtpl.Outbid, map[string]string{
		"Name":    user.DisplayName,
		"Listing": n.listing,
		"NewBid":  formatUSD(n.newCents),
		"YourBid": formatUSD(n.oldCents),
		"URL":     s.webOrigin + "/listings/" + n.listingID.String(),
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "outbid email: render", "err", err)
		return
	}
	if err := s.mailer.Send(ctx, user.Email, subject, body); err != nil {
		s.logger.ErrorContext(ctx, "outbid email: send", "user_id", n.userID, "err", err)
	}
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
			return closeAuction(ctx, tx, terms, id)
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

func closeAuction(ctx context.Context, tx pgx.Tx, terms dealTerms, listingID uuid.UUID) error {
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
		return repos.AddAudit(ctx, tx, l.SellerID, "auction.ended_unsold", "listing", listingID,
			map[string]any{"bidCount": l.BidCount, "highBidCents": l.CurrentBidCents})
	}
	top, err := repos.TopBid(ctx, tx, listingID)
	if err != nil {
		return err
	}
	dealID, err := openDeal(ctx, tx, terms, l, dealOrigin{buyerID: top.BidderID, amountCents: top.AmountCents, bidID: &top.ID})
	if err != nil {
		return err
	}
	return repos.AddAudit(ctx, tx, top.BidderID, "auction.won", "deal", dealID,
		map[string]any{"bidId": top.ID, "amountCents": top.AmountCents, "feeBps": terms.feeBps})
}

// RunCloser closes due auctions every interval until ctx is cancelled.
func (s *AuctionService) RunCloser(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if n, err := s.CloseDue(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.logger.ErrorContext(ctx, "close auctions", "err", err)
		} else if n > 0 {
			s.logger.InfoContext(ctx, "closed auctions", "count", n)
		}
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
	dollars, rem := cents/100, cents%100
	digits := fmt.Sprintf("%d", dollars)
	out := make([]byte, 0, len(digits)+len(digits)/3)
	for i, c := range []byte(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	if rem != 0 {
		return fmt.Sprintf("$%s.%02d", out, rem)
	}
	return "$" + string(out)
}
