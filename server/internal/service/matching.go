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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	// matchesMaxAge is how old stored matches may be before they are rebuilt,
	// so buyers who arrive after publishing are counted.
	matchesMaxAge      = time.Hour
	invitationPageSize = 100
)

// computeBuyerMatches rebuilds which buyers a listing suits, from buyer
// profiles and saved searches. Run it in a transaction; publishing does.
func computeBuyerMatches(ctx context.Context, tx repos.DBTX, listingID uuid.UUID) error {
	subject, err := repos.GetMatchSubject(ctx, tx, listingID)
	if err != nil {
		return err
	}
	matches := map[uuid.UUID]repos.BuyerMatch{}

	profiles, err := repos.CandidateProfiles(ctx, tx, subject)
	if err != nil {
		return err
	}
	if len(profiles) > 0 {
		rates, err := repos.LoadFXRates(ctx, tx)
		if err != nil {
			return err
		}
		for _, p := range profiles {
			if profileFits(p, subject, rates) {
				m := matches[p.UserID]
				m.FromProfile = true
				matches[p.UserID] = m
			}
		}
	}

	searches, err := repos.SearchesToMatch(ctx, tx, subject.SellerID)
	if err != nil {
		return err
	}
	for _, ss := range searches {
		if matches[ss.UserID].FromSearch {
			continue
		}
		_, filter, err := parseSearch(ss.Query)
		if err != nil {
			slog.WarnContext(ctx, "saved search no longer parses", "search", ss.ID, "err", err)
			continue
		}
		filter.EarlyAccess = true // who may be invited early is decided when inviting
		filter, _, err = resolveDisplayFilter(ctx, tx, filter)
		if err != nil {
			slog.WarnContext(ctx, "saved search currency no longer resolves", "search", ss.ID, "err", err)
			continue
		}
		// The marketplace's own WHERE clause, so matches agree with search.
		ok, err := repos.ListingMatches(ctx, tx, listingID, filter)
		if err != nil {
			return err
		}
		if ok {
			m := matches[ss.UserID]
			m.FromSearch = true
			matches[ss.UserID] = m
		}
	}
	return repos.ReplaceMatches(ctx, tx, listingID, matches)
}

// profileFits checks a buyer's budget and MRR range. Both are in US dollars, so
// a listing in another currency is converted; without a rate it doesn't fit a
// stated range. An MRR range is ignored when the listing keeps its financials
// behind an NDA, so a match says nothing about hidden figures.
func profileFits(p repos.ProfileCriteria, l repos.MatchSubject, rates fx.Rates) bool {
	inRange := func(cents int64, lo, hi *int64) bool {
		if lo == nil && hi == nil {
			return true
		}
		if l.Currency != "USD" {
			var ok bool
			if cents, ok = rates.Convert(cents, l.Currency, "USD"); !ok {
				return false
			}
		}
		return (lo == nil || cents >= *lo) && (hi == nil || cents <= *hi)
	}
	if !inRange(l.PriceCents, p.BudgetMin, p.BudgetMax) {
		return false
	}
	if l.Channel {
		return true // it has no MRR to compare; CandidateProfiles checked the rest
	}
	if p.MinMRR == nil && p.MaxMRR == nil {
		return true
	}
	if l.FinancialsHidden {
		// Only the other criteria count. A profile with nothing else can't match.
		return p.BudgetMin != nil || p.BudgetMax != nil || len(p.Categories) > 0 || len(p.BusinessModels) > 0
	}
	var mrr int64 // pre-revenue listings have none
	if l.MRRCents != nil {
		mrr = *l.MRRCents
	}
	return inRange(mrr, p.MinMRR, p.MaxMRR)
}

// MatchingService introduces sellers' listings to buyers they suit.
type MatchingService struct {
	pool *pgxpool.Pool
}

// NewMatchingService creates a MatchingService.
func NewMatchingService(pool *pgxpool.Pool) *MatchingService { return &MatchingService{pool: pool} }

var errNoListingToMatch = apierr.NotFound("This product has no listing that is for sale.")

// publishedForOwner returns the owner's published listing of a product, with
// fresh matches.
func publishedForOwner(ctx context.Context, tx repos.DBTX, ownerID, productID uuid.UUID) (uuid.UUID, error) {
	id, computed, err := repos.OwnedPublishedListing(ctx, tx, ownerID, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return id, errNoListingToMatch
	}
	if err != nil {
		return id, err
	}
	if computed == nil || time.Since(*computed) > matchesMaxAge {
		if err := computeBuyerMatches(ctx, tx, id); err != nil {
			return id, err
		}
	}
	return id, nil
}

func matchSummary(ctx context.Context, tx repos.DBTX, listingID uuid.UUID) (models.ListingMatchSummary, error) {
	out := models.ListingMatchSummary{ListingID: listingID, DeclineReasons: []models.ReasonCount{}}
	_, public, _, err := repos.ListingVisibility(ctx, tx, listingID)
	if err != nil {
		return out, err
	}
	out.EarlyAccess = !public
	if out.Matched, out.Invitable, err = repos.MatchCounts(ctx, tx, listingID, models.MaxInvitationsPerWeek, out.EarlyAccess); err != nil {
		return out, err
	}
	var reasons map[string]int
	if out.Invited, out.Declined, reasons, err = repos.InvitationCounts(ctx, tx, listingID); err != nil {
		return out, err
	}
	out.Remaining = max(models.MaxInvitationsPerListing-out.Invited, 0)
	for _, r := range models.DeclineReasons {
		if n := reasons[r]; n > 0 {
			out.DeclineReasons = append(out.DeclineReasons, models.ReasonCount{Reason: r, Count: n})
		}
	}
	return out, nil
}

// Matches returns the seller's view of who fits their published listing: counts only.
func (s *MatchingService) Matches(ctx context.Context, ownerID, productID uuid.UUID) (models.ListingMatchSummary, error) {
	var out models.ListingMatchSummary
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := publishedForOwner(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		out, err = matchSummary(ctx, tx, id)
		return err
	})
	return out, err
}

// Invite invites up to count of the best matched buyers. The seller never
// learns who they are, and a listing sends at most 20 invitations in all.
func (s *MatchingService) Invite(ctx context.Context, ownerID, productID uuid.UUID, count int) (models.ListingMatchSummary, error) {
	var out models.ListingMatchSummary
	if count < 1 || count > models.MaxInvitationsPerListing {
		return out, apierr.Validation(fmt.Sprintf("Invite between 1 and %d buyers.", models.MaxInvitationsPerListing))
	}
	if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
		return out, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One sender at a time, so a buyer's weekly cap can't be beaten by two sellers at once.
		if err := repos.LockInvitations(ctx, tx); err != nil {
			return err
		}
		id, err := publishedForOwner(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		before, err := matchSummary(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Remaining == 0 {
			return apierr.Conflict(fmt.Sprintf("This listing has sent all %d of its invitations.", models.MaxInvitationsPerListing))
		}
		buyers, err := repos.InvitableBuyers(ctx, tx, id, models.MaxInvitationsPerWeek, before.EarlyAccess, min(count, before.Remaining))
		if err != nil {
			return err
		}
		if len(buyers) == 0 {
			return apierr.Conflict("No matched buyer can be invited right now. Check back later.")
		}
		cards, err := repos.ListingSummariesByID(ctx, tx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		if len(cards) == 0 {
			return errNoListingToMatch
		}
		card := cards[0]
		parts := strings.Join(append([]string{formatMoneyIn(card.PriceNow(), card.Currency)}, channelFacts(card)...), " · ")
		if card.MRRCents != nil && *card.MRRCents > 0 {
			parts += " · MRR " + formatMoneyIn(*card.MRRCents, card.Currency)
		}
		for _, buyer := range buyers {
			invitation, err := repos.InsertInvitation(ctx, tx, id, buyer)
			if err != nil {
				return err
			}
			name, err := shownName(ctx, tx, id, buyer)
			if err != nil {
				return err
			}
			if err := enqueue(ctx, tx, notice{
				userID: buyer, key: emailtpl.ListingInvitation, dedupe: invitation.String(), path: "/account/invitations",
				title: "You might be interested in " + name, body: parts,
				data: map[string]string{"Listing": name, "Summary": parts},
			}); err != nil {
				return err
			}
		}
		if err := repos.AddAudit(ctx, tx, ownerID, "listing.buyers_invited", "listing", id, map[string]any{"count": len(buyers)}); err != nil {
			return err
		}
		out, err = matchSummary(ctx, tx, id)
		return err
	})
	return out, err
}

// Invitations lists what sellers have invited this buyer to look at.
func (s *MatchingService) Invitations(ctx context.Context, buyerID uuid.UUID) ([]models.Invitation, error) {
	rows, err := repos.InvitationsFor(ctx, s.pool, buyerID, invitationPageSize)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ListingID
	}
	cards, err := repos.ListingSummariesByID(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]models.ListingSummary{}
	for _, c := range cards {
		byID[c.ID] = c
	}
	out := []models.Invitation{}
	for _, r := range rows {
		if card, ok := byID[r.ListingID]; ok {
			out = append(out, models.Invitation{ID: r.ID, CreatedAt: r.CreatedAt, DeclinedAt: r.DeclinedAt, DeclineReason: r.DeclineReason, Listing: card})
		}
	}
	return out, nil
}

// Decline records that the buyer isn't interested, and why. Sellers see only totals.
func (s *MatchingService) Decline(ctx context.Context, buyerID, invitationID uuid.UUID, reason string) error {
	if !models.Valid(reason, models.DeclineReasons) {
		return apierr.Validation("Choose why you aren't interested.")
	}
	err := repos.DeclineInvitation(ctx, s.pool, buyerID, invitationID, reason)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.NotFound("Invitation not found.")
	}
	return err
}
