package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metaads"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// Paid listing boosts, fulfilled by staff in Meta Ads Manager (epic 32 phase
// B). Product Exit is the advertiser. The rules every path keeps:
//
//  1. The creative comes only from the anonymous masked view
//     (ListingService.Detail(ctx, id, nil)).
//  2. Only public, published listings are boosted (listingPublicSQL); a boost
//     never shortens early access.
//  3. Revenue is claimed only when connector-verified and not NDA-hidden.
//  4. Staff approve every ad, and so does the seller.
//  5. Targeting never includes a sanctioned country (loadSanctionedCountries).
//
// Every status change goes through transitionBoost, under the row lock, and is
// audited as boost.<status>. Phase C replaces only the fulfilment steps (mark
// launched, daily stats, the pause/resume staff tasks): the transitions record
// the wanted Meta state in external.desired_status for its syncer.

// CodeBoostNotAvailable is returned when a listing can't be boosted now.
const CodeBoostNotAvailable = "BOOST_NOT_AVAILABLE"

const (
	// BoostSource is the ?src= a boost's landing URL carries (analytics source paid).
	BoostSource = "boost"
	// boostResultsDelay lets the ad platform's late figures arrive before the
	// results email and the final reach refund.
	boostResultsDelay = 48 * time.Hour
	boostBatch        = 50
	// Desired Meta states (external.desired_status).
	boostDesiredActive  = "active"
	boostDesiredPaused  = "paused"
	boostDesiredStopped = "stopped"
)

// boostMoves are the allowed status changes. Beyond the spec's table:
// approved goes back to pending_approval when the mask forces a new creative,
// scheduled can pause (a campaign set up in Ads Manager that must not start),
// and a resume before the start date returns to scheduled. Phase C adds Meta
// disapproving an ad that already ran (running/paused -> rejected) and staff's
// one retry after that (rejected -> approved), and a launch that finds the
// listing under offer (approved -> paused).
//
// The ends must always be possible: every active status can be cancelled, and
// every status that may have run (scheduled past its start before the
// scheduler flipped it, running, paused) can be completed. A sale, an auction
// close or a removal ends the boost inside its own transaction, so a missing
// move here would block them (TestBoostEndsAreAlwaysAllowed).
var boostMoves = map[string][]string{
	models.BoostPendingApproval:  {models.BoostChangesRequested, models.BoostApproved, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
	models.BoostChangesRequested: {models.BoostPendingApproval, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
	models.BoostApproved:         {models.BoostScheduled, models.BoostRunning, models.BoostPaused, models.BoostPendingApproval, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
	models.BoostScheduled:        {models.BoostRunning, models.BoostPaused, models.BoostCompleted, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
	models.BoostRunning:          {models.BoostPaused, models.BoostCompleted, models.BoostCancelled, models.BoostRejected},
	models.BoostPaused:           {models.BoostRunning, models.BoostScheduled, models.BoostCompleted, models.BoostCancelled, models.BoostRejected},
	models.BoostRejected:         {models.BoostApproved},
}

// boostMoveAllowed reports whether a boost may go from one status to another.
func boostMoveAllowed(from, to string) bool { return slices.Contains(boostMoves[from], to) }

// BoostService runs boosts: the Studio card, the staff queue, the lifecycle
// hooks and the scheduler.
type BoostService struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	listings *ListingService
	images   *storage.Images
	origin   string
	secret   []byte
	now      func() time.Time
	// Phase C: the Marketing API credentials (read live), an overridable
	// base URL (tests), Meta's rate-limit state and the account read cache.
	settings     Settings
	metaBase     string
	throttle     *metaads.Throttle
	accountCache *metaAccountCache
}

// NewBoostService builds the service. secret signs the "would you boost
// again" links; origin is the site the emails and landing URLs point at.
func NewBoostService(pool *pgxpool.Pool, logger *slog.Logger, listings *ListingService, images *storage.Images, origin string, secret []byte) *BoostService {
	if logger == nil {
		logger = slog.Default()
	}
	if listings == nil {
		listings = NewListingService(pool)
	}
	return &BoostService{pool: pool, logger: logger, listings: listings, images: images,
		origin: strings.TrimRight(origin, "/"), secret: secret, now: time.Now,
		throttle: &metaads.Throttle{}, accountCache: &metaAccountCache{}}
}

var errBoostNotFound = apierr.NotFound("Boost not found.")

func boostUnavailable(reason, message string) *apierr.Error {
	e := apierr.New(http.StatusConflict, CodeBoostNotAvailable, message)
	e.Reason = reason
	return e
}

// boostLandingURL is where the ad sends people: the listing's canonical path
// (the generic slug while identity is hidden) with the paid-traffic tags.
func boostLandingURL(origin, path string, boostID uuid.UUID) string {
	return origin + path + "?src=" + BoostSource + "&utm_source=meta&utm_medium=paid_social&utm_campaign=boost-" + boostID.String()[:8]
}

// boostCampaignName is the name of every Ads Manager object for a boost.
func boostCampaignName(id uuid.UUID) string { return "PE-boost-" + id.String()[:8] }

// --- Eligibility ---

func boostsEnabled(ctx context.Context, db repos.DBTX) (bool, error) {
	var on bool
	if err := repos.GetSetting(ctx, db, "boost_enabled", &on); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return false, err
	}
	return on, nil
}

// listingBoostable says whether a listing state allows a boost (rule 2).
func listingBoostable(s repos.BoostListingState) models.BoostEligibility {
	not := func(detail, msg string) models.BoostEligibility {
		return models.BoostEligibility{Reason: models.BoostReasonNotPublic, Detail: detail, Message: msg}
	}
	switch s.Status {
	case models.ListingPublished:
		if s.Public {
			return models.BoostEligibility{Eligible: true}
		}
		return not("early_access", "A boost can start once the listing is visible to everyone, after early access.")
	case models.ListingDraft:
		return not("draft", "Publish the listing first. Only a public listing can be boosted.")
	case models.ListingPendingReview:
		return not("in_review", "The listing is waiting for review. It can be boosted once it is published.")
	case models.ListingUnderOffer:
		return not("under_offer", "The listing is under offer, so it can't be boosted now.")
	case models.ListingSold:
		return not("sold", "The listing has sold.")
	case models.ListingRemoved:
		return not("removed", "The listing was removed.")
	case models.ListingEnded:
		return not("ended", "The listing has ended.")
	}
	return not(s.Status, "Only a published, public listing can be boosted.")
}

// boostEligibility checks whether a product's listing can be boosted now.
func boostEligibility(ctx context.Context, db repos.DBTX, productID uuid.UUID, checkEnabled bool) (models.BoostEligibility, repos.BoostListingState, error) {
	listing, err := repos.ListingForBoost(ctx, db, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.BoostEligibility{Reason: models.BoostReasonNotPublic, Detail: "no_listing",
			Message: "Create and publish a listing first."}, listing, nil
	}
	if err != nil {
		return models.BoostEligibility{}, listing, err
	}
	if active, err := repos.HasActiveBoost(ctx, db, listing.ListingID); err != nil {
		return models.BoostEligibility{}, listing, err
	} else if active {
		return models.BoostEligibility{Reason: models.BoostReasonAlreadyBoosted, Detail: "already_boosted",
			Message: "This listing already has a boost. One boost runs at a time."}, listing, nil
	}
	if checkEnabled {
		if on, err := boostsEnabled(ctx, db); err != nil {
			return models.BoostEligibility{}, listing, err
		} else if !on {
			return models.BoostEligibility{Reason: models.BoostReasonDisabled, Detail: "disabled",
				Message: "Boosts aren't on sale at the moment."}, listing, nil
		}
	}
	return listingBoostable(listing), listing, nil
}

// checkBoostPurchase is the checkout guard (32.B1): the caller owns the
// product (Checkout checked), boosts are on, the listing is public and has no
// active boost.
func checkBoostPurchase(ctx context.Context, db repos.DBTX, productID uuid.UUID) error {
	el, _, err := boostEligibility(ctx, db, productID, true)
	if err != nil {
		return err
	}
	if !el.Eligible {
		return boostUnavailable(el.Reason, el.Message)
	}
	return nil
}

// checkBoostProduct keeps a boost package sellable as one: a one-time listing
// purchase with days, a media budget below the price, and a reach promise.
func checkBoostProduct(p models.BillingProduct) error {
	if !p.IsBoost() {
		return nil
	}
	switch {
	case p.Kind != models.BillingKindOneTime || p.Subject() != models.SubjectListing || p.DurationDays() <= 0:
		return apierr.Validation("A boost is a one-time purchase for a listing, with duration_days.")
	case p.MediaBudgetCents() <= 0 || p.MediaBudgetCents() > p.AmountCents:
		return apierr.Validation("A boost needs metadata.media_budget_cents above zero and no more than the price.")
	case p.MinReach() <= 0:
		return apierr.Validation("A boost needs metadata.min_reach, the people it promises to reach.")
	}
	return nil
}

func boostPackageOf(p models.BillingProduct) models.BoostPackage {
	return models.BoostPackage{
		ProductKey: p.Key, Name: p.Name, Description: p.Description, AmountCents: p.AmountCents,
		Currency: strings.ToUpper(p.Currency), Days: p.DurationDays(), MediaBudgetCents: p.MediaBudgetCents(), MinReach: p.MinReach(),
	}
}

// boostPackagesOnSale lists active, Stripe-synced boost packages, shortest first.
func boostPackagesOnSale(ctx context.Context, db repos.DBTX) ([]models.BoostPackage, error) {
	catalog, err := repos.ListBillingProducts(ctx, db, true)
	if err != nil {
		return nil, err
	}
	out := []models.BoostPackage{}
	for _, p := range catalog {
		if p.Active && p.Synced && checkBoostProduct(p) == nil && p.IsBoost() {
			out = append(out, boostPackageOf(p))
		}
	}
	slices.SortStableFunc(out, func(a, b models.BoostPackage) int { return a.Days - b.Days })
	return out, nil
}

// --- Transitions ---

// boostChange describes one audited change to a locked boost.
type boostChange struct {
	from []string // allowed current statuses (nil: any for a non-status change)
	to   string   // new status, or "" for a change that keeps it
	// decide picks the new status from the locked row instead of to.
	decide func(b repos.BoostRow) string
	actor  *uuid.UUID
	action string // audit action when to is ""
	reason string
	data   map[string]any
	apply  func(b *repos.BoostRow) error
}

// transitionBoost locks the row, checks the move, applies the change and
// writes audit_log boost.<status> (or boost.<action>). It returns the saved row.
func transitionBoost(ctx context.Context, tx pgx.Tx, id uuid.UUID, c boostChange) (repos.BoostRow, error) {
	b, err := repos.LockBoost(ctx, tx, id)
	if errors.Is(err, repos.ErrNotFound) {
		return b, errBoostNotFound
	}
	if err != nil {
		return b, err
	}
	if c.from != nil && !slices.Contains(c.from, b.Status) {
		return b, apierr.Conflict("This boost is " + strings.ReplaceAll(b.Status, "_", " ") + ", so that can't be done now.")
	}
	from := b.Status
	if c.decide != nil {
		c.to = c.decide(b)
	}
	move := c.to != "" && c.to != b.Status
	if move && !boostMoveAllowed(b.Status, c.to) {
		return b, apierr.Conflict("A boost can't go from " + b.Status + " to " + c.to + ".")
	}
	// apply sees the row as it was (its old status), then the move lands.
	if c.apply != nil {
		if err := c.apply(&b); err != nil {
			return b, err
		}
	}
	if move {
		b.Status = c.to
		if c.to != models.BoostPaused {
			b.PauseReason, b.PausedAt = "", nil
		}
	}
	if err := repos.SaveBoost(ctx, tx, b); err != nil {
		return b, err
	}
	action := "boost." + c.action
	if c.to != "" {
		action = "boost." + c.to
	}
	data := map[string]any{"from": from, "to": b.Status}
	if c.reason != "" {
		data["reason"] = c.reason
	}
	for k, v := range c.data {
		data[k] = v
	}
	if c.actor != nil {
		err = repos.AddAudit(ctx, tx, *c.actor, action, "boost", b.ID, data)
	} else {
		err = repos.AddSystemAudit(ctx, tx, action, "boost", b.ID, data)
	}
	return b, err
}

// boostStarted reports whether the ad has begun running: its start date
// passed while it was scheduled, running or paused.
func boostStarted(b repos.BoostRow, now time.Time) bool {
	return b.StartsAt != nil && !b.StartsAt.After(now) &&
		(b.Status == models.BoostRunning || b.Status == models.BoostPaused || b.Status == models.BoostScheduled)
}

func setDesired(b *repos.BoostRow, state string) {
	if b.External == nil {
		b.External = map[string]any{}
	}
	b.External["desired_status"] = state
}

// metaWanted is the campaign status Meta should have for a boost's status:
// active only while scheduled or running; paused while it waits (paused, or
// back in review); stopped once it ended. An approved boost belongs to the
// launcher, which records what it wants.
func metaWanted(b repos.BoostRow) string {
	switch b.Status {
	case models.BoostScheduled, models.BoostRunning:
		return boostDesiredActive
	case models.BoostApproved:
		return extString(b, extDesired)
	case models.BoostPendingApproval, models.BoostChangesRequested, models.BoostPaused:
		return boostDesiredPaused
	}
	return boostDesiredStopped
}

// boostSpendUnknown reports whether the ad may have spent without our
// knowing yet: the campaign was switched on in Meta and the final figures
// (stats_frozen_at) aren't in.
func boostSpendUnknown(b repos.BoostRow) bool {
	return b.Fulfilment == models.BoostMetaAPI && extString(b, extLaunched) != "" && b.StatsFrozenAt == nil
}

func boostMoneyOf(b repos.BoostRow, spendUnknown bool) boostMoney {
	return boostMoney{PriceCents: b.PriceCents, MediaBudgetCents: b.MediaBudgetCents, SpendCents: b.SpendCents,
		Impressions: b.Impressions, Reach: b.Reach, MinReach: b.MinReach, SpendUnknown: spendUnknown}
}

// flagRefund computes the total refund due for a cause and flags it for staff.
func flagRefund(b *repos.BoostRow, cause string, now time.Time) {
	flagRefundWith(b, cause, now, boostSpendUnknown(*b))
}

// flagRefundWith is flagRefund with the spend known (false) or not. Once the
// results email told the seller a refund, later figures can raise it but
// never lower it: the change goes to staff (the refund task), not back to the
// seller.
func flagRefundWith(b *repos.BoostRow, cause string, now time.Time, spendUnknown bool) {
	cents := boostRefundCents(cause, boostMoneyOf(*b, spendUnknown))
	if b.ResultsSentAt != nil && b.RefundReason == cause {
		cents = max(cents, b.RefundCents)
	}
	b.RefundReason, b.RefundCents = cause, cents
	switch {
	case cents == 0:
		b.RefundFlaggedAt = nil
	case b.RefundFlaggedAt == nil:
		b.RefundFlaggedAt = &now
	}
}

// boostRefundOutstanding is what staff still have to refund: the total due
// less what Stripe reports refunded (a partial refund leaves the rest).
func boostRefundOutstanding(b repos.BoostRow) int64 {
	if b.RefundFlaggedAt == nil {
		return 0
	}
	return max(b.RefundCents-b.RefundIssuedCents, 0)
}

// awaitingNewCreative reports whether a paused boost waits for both sides to
// approve a new creative (the NDA mask changed while it was live).
func awaitingNewCreative(b repos.BoostRow) bool {
	return b.Status == models.BoostPaused && (b.SellerApprovedAt == nil || b.StaffApprovedAt == nil)
}

// pauseBoost moves a running or scheduled boost to paused.
func pauseBoost(b *repos.BoostRow, reason string, now time.Time) {
	b.Status, b.PauseReason, b.PausedAt = models.BoostPaused, reason, &now
	setDesired(b, boostDesiredPaused)
}

// resumeBoost adds the paused time that fell after the start to ends_at and
// returns where the boost goes back to: running, or scheduled before its start.
func resumeBoost(b *repos.BoostRow, now time.Time) string {
	if b.PausedAt != nil && b.StartsAt != nil {
		from := *b.PausedAt
		if b.StartsAt.After(from) {
			from = *b.StartsAt
		}
		if gap := now.Sub(from); gap > 0 {
			b.PausedSeconds += int64(gap / time.Second)
			if b.EndsAt != nil {
				end := b.EndsAt.Add(gap.Truncate(time.Second))
				b.EndsAt = &end
			}
		}
	}
	setDesired(b, boostDesiredActive)
	// No start yet (a Marketing API boost that hasn't delivered), or one in
	// the future: it waits as scheduled.
	if b.StartsAt == nil || b.StartsAt.After(now) {
		return models.BoostScheduled
	}
	return models.BoostRunning
}

// endBoost finishes a boost for a cause: completed when it ran and the cause
// is a normal end, cancelled otherwise. It flags the refund (a reach
// shortfall waits for the final figures, in sendResults) and schedules the
// results email for boosts that ran, or that Meta may have spent on.
func endBoost(b *repos.BoostRow, cause string, now time.Time) string {
	ran := boostStarted(*b, now)
	to := models.BoostCancelled
	switch {
	case ran && (cause == boostCauseSold || cause == boostCauseListingEnded || cause == boostCauseStaffEnded || cause == boostCauseCompleted):
		to = models.BoostCompleted
	case !ran && (cause == boostCauseSold || cause == boostCauseListingEnded):
		cause = boostCauseUnavailable // it never ran: full refund
	case !ran && cause == boostCauseStaffEnded:
		cause = boostCauseStaffCancelled
	}
	b.EndedAt, b.EndReason = &now, cause
	setDesired(b, boostDesiredStopped)
	if ran || boostSpendUnknown(*b) {
		// The results (and the final refund) wait for late figures: 48 hours of
		// staff entering stats, or the syncer's three days of pulls (it freezes
		// the totals then).
		delay := boostResultsDelay
		if b.Fulfilment == models.BoostMetaAPI {
			delay = boostMetaFinalSync
		}
		due := now.Add(delay)
		b.ResultsDueAt = &due
	}
	if cause == boostCauseCompleted {
		// The reach promise is measured on the final figures: flagged then.
		b.RefundReason, b.RefundCents, b.RefundFlaggedAt = cause, 0, nil
	} else {
		flagRefund(b, cause, now)
	}
	return to
}

// boostRefundTask keeps the boost's refund task in step with what is still
// owed: it opens it, rewrites its amount, or closes it when nothing is.
func boostRefundTask(ctx context.Context, tx pgx.Tx, b repos.BoostRow) error {
	return boostRefundTaskWith(ctx, tx, b, "")
}

// boostRefundTaskWith is boostRefundTask with the task's text (detail "" for the usual one).
func boostRefundTaskWith(ctx context.Context, tx pgx.Tx, b repos.BoostRow, detail string) error {
	owed := boostRefundOutstanding(b)
	if owed <= 0 {
		return repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostRefund}, "no refund outstanding")
	}
	if detail == "" {
		detail = fmt.Sprintf("Refund %s in Stripe (%s).", formatPrice(owed, b.Currency), b.RefundReason)
		if b.RefundIssuedCents > 0 {
			detail = fmt.Sprintf("Refund %s more in Stripe (%s; %s of %s already refunded).", formatPrice(owed, b.Currency),
				b.RefundReason, formatPrice(b.RefundIssuedCents, b.Currency), formatPrice(b.RefundCents, b.Currency))
		}
	}
	return repos.UpsertBoostTask(ctx, tx, models.TaskBoostRefund, b.ID, b.ListingID, detail)
}

// --- Lifecycle hooks, called inside the transaction that changes the listing ---

// boostsFollowListing keeps a listing's boost in step with its new status:
// under offer pauses it, back to published resumes it, sold or ended ends it.
func boostsFollowListing(ctx context.Context, tx pgx.Tx, listingID uuid.UUID, status string) error {
	switch status {
	case models.ListingUnderOffer:
		return boostsUnderOffer(ctx, tx, listingID)
	case models.ListingPublished:
		return boostsBackOnSale(ctx, tx, listingID)
	case models.ListingSold:
		return boostsListingGone(ctx, tx, listingID, boostCauseSold)
	case models.ListingEnded:
		return boostsListingGone(ctx, tx, listingID, boostCauseListingEnded)
	}
	return nil
}

func boostsUnderOffer(ctx context.Context, tx pgx.Tx, listingID uuid.UUID) error {
	ids, err := repos.ActiveBoostIDs(ctx, tx, listingID, []string{models.BoostRunning, models.BoostScheduled})
	if err != nil {
		return err
	}
	now := time.Now()
	for _, id := range ids {
		b, err := transitionBoost(ctx, tx, id, boostChange{to: models.BoostPaused, reason: models.BoostPauseUnderOffer,
			apply: func(b *repos.BoostRow) error { pauseBoost(b, models.BoostPauseUnderOffer, now); return nil }})
		if err != nil {
			return err
		}
		if err := boostPausedFollowUp(ctx, tx, b, "Paused while the listing is under offer."); err != nil {
			return err
		}
	}
	return nil
}

func boostsBackOnSale(ctx context.Context, tx pgx.Tx, listingID uuid.UUID) error {
	ids, err := repos.ActiveBoostIDs(ctx, tx, listingID, []string{models.BoostPaused})
	if err != nil {
		return err
	}
	now := time.Now()
	for _, id := range ids {
		cur, err := repos.LockBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.PauseReason != models.BoostPauseUnderOffer || awaitingNewCreative(cur) {
			continue // a staff or mask pause waits for its own fix
		}
		b, err := transitionBoost(ctx, tx, id, boostChange{reason: "listing back on sale",
			decide: func(b repos.BoostRow) string { return resumeBoost(&b, now) },
			apply:  func(b *repos.BoostRow) error { resumeBoost(b, now); return nil }})
		if err != nil {
			return err
		}
		if err := boostResumedFollowUp(ctx, tx, b); err != nil {
			return err
		}
	}
	return nil
}

// boostsListingGone ends a listing's active boosts: sold or ended (cause
// sold/listing_ended), removed by moderation (removed) or by the seller's
// suspension (suspended).
func boostsListingGone(ctx context.Context, tx pgx.Tx, listingID uuid.UUID, cause string) error {
	ids, err := repos.ActiveBoostIDs(ctx, tx, listingID, models.BoostActiveStatuses)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, id := range ids {
		if err := endBoostTx(ctx, tx, id, cause, nil, now); err != nil {
			return err
		}
	}
	return nil
}

// endBoostTx ends one boost for a cause, under its row lock, with the
// follow-ups (stop task, refund task, the seller's email).
func endBoostTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, cause string, actor *uuid.UUID, now time.Time) error {
	hadCampaign := false
	b, err := transitionBoost(ctx, tx, id, boostChange{reason: cause, actor: actor,
		decide: func(b repos.BoostRow) string {
			hadCampaign = b.Status == models.BoostScheduled || b.Status == models.BoostRunning || b.Status == models.BoostPaused
			return endBoost(&b, cause, now)
		},
		apply: func(b *repos.BoostRow) error { endBoost(b, cause, now); return nil }})
	if err != nil {
		return err
	}
	return boostEndedFollowUp(ctx, tx, b, hadCampaign)
}

// boostsDealEnded ends a listing's boosts when a deal ended without putting
// the listing back on sale (Escrow.com refunded the buyer and the listing
// stays under offer for the seller to relist): they'd wait paused forever.
func boostsDealEnded(ctx context.Context, tx pgx.Tx, listingID uuid.UUID) error {
	l, err := repos.ListingBoostState(ctx, tx, listingID)
	if err != nil {
		return err
	}
	if l.Status == models.ListingPublished {
		return nil
	}
	return boostsListingGone(ctx, tx, listingID, boostCauseListingEnded)
}

// boostEntitlementRevoked cancels the active boost an entitlement paid for,
// when staff revoke it or its payment is disputed, with no actor then (no
// refund is flagged: staff decide that in Stripe).
func boostEntitlementRevoked(ctx context.Context, tx pgx.Tx, entitlementID uuid.UUID, actor *uuid.UUID) error {
	id, err := repos.ActiveBoostForEntitlement(ctx, tx, entitlementID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return endBoostTx(ctx, tx, id, boostCauseRevoked, actor, time.Now())
}

// boostEndedFollowUp asks staff to stop a campaign that exists in Ads Manager
// and to issue any refund, and tells the seller when a paid boost never ran.
func boostEndedFollowUp(ctx context.Context, tx pgx.Tx, b repos.BoostRow, hadCampaign bool) error {
	// A Marketing API boost is stopped by the launcher and syncer (desired_status), not by staff.
	if hadCampaign && b.Fulfilment != models.BoostMetaAPI {
		if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostStop, b.ID, b.ListingID,
			"Stop campaign "+boostCampaignName(b.ID)+" in Ads Manager: "+strings.TrimSuffix(boostCauseText(b.EndReason), ".")+"."); err != nil {
			return err
		}
	}
	if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostPause, models.TaskBoostResume, models.TaskBoostReview},
		"superseded: the boost ended"); err != nil {
		return err
	}
	if err := boostRefundTask(ctx, tx, b); err != nil {
		return err
	}
	// "Didn't start, full refund" only when that is final; a boost Meta may
	// have spent on hears from sendResults once the figures are in.
	if b.Status == models.BoostCancelled && b.ResultsDueAt == nil && b.RefundCents > 0 && b.RefundCents == b.PriceCents &&
		b.EndReason != boostCauseSellerCancelled {
		return notifyBoostNotStarted(ctx, tx, b, boostCauseText(b.EndReason))
	}
	return nil
}

// boostPausedFollowUp asks staff to pause the campaign and tells the seller.
func boostPausedFollowUp(ctx context.Context, tx pgx.Tx, b repos.BoostRow, why string) error {
	if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostResume}, "superseded: paused again"); err != nil {
		return err
	}
	if b.Fulfilment != models.BoostMetaAPI {
		if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostPause, b.ID, b.ListingID,
			"Pause campaign "+boostCampaignName(b.ID)+" in Ads Manager: "+why); err != nil {
			return err
		}
	}
	return notifyBoost(ctx, tx, b, emailtpl.BoostPaused, fmt.Sprintf("%d", b.PausedAt.Unix()),
		"Your boost is paused", why, map[string]string{"Reason": why})
}

// boostResumedFollowUp asks staff to resume the campaign and tells the seller.
func boostResumedFollowUp(ctx context.Context, tx pgx.Tx, b repos.BoostRow) error {
	if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostPause}, "superseded: resumed"); err != nil {
		return err
	}
	ends := ""
	if b.EndsAt != nil {
		ends = b.EndsAt.UTC().Format("January 2, 2006")
	}
	if b.Fulfilment != models.BoostMetaAPI {
		if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostResume, b.ID, b.ListingID,
			"Resume campaign "+boostCampaignName(b.ID)+" in Ads Manager and set its end to "+ends+" (paused time added)."); err != nil {
			return err
		}
	}
	return notifyBoost(ctx, tx, b, emailtpl.BoostResumed, fmt.Sprintf("%d", time.Now().UnixNano()),
		"Your boost is running again", "It now ends "+ends+".", map[string]string{"Ends": ends})
}

// notifyBoost queues a boost email to its seller. The name is the one the
// seller sees (their own listing); no email address goes into the data.
func notifyBoost(ctx context.Context, tx repos.DBTX, b repos.BoostRow, key, dedupe, title, body string, data map[string]string) error {
	name, err := shownName(ctx, tx, b.ListingID, b.UserID)
	if err != nil {
		return err
	}
	all := map[string]string{"Listing": name}
	for k, v := range data {
		all[k] = v
	}
	if _, ok := all["Package"]; !ok {
		all["Package"] = boostPackageName(ctx, tx, b.PackageKey)
	}
	path := studioListingPath(b.ProductID)
	if owner, err := repos.ProductOwner(ctx, tx, b.ProductID); err != nil {
		return err
	} else if owner != b.UserID {
		path = "/studio/archive" // sold: the listing's Studio page is the buyer's now
	}
	return enqueue(ctx, tx, notice{
		userID: b.UserID, key: key, dedupe: b.ID.String() + ":" + dedupe, path: path,
		title: name + ": " + strings.ToLower(title[:1]) + title[1:], body: body, data: all,
	})
}

func boostPackageName(ctx context.Context, db repos.DBTX, key string) string {
	p, err := repos.GetBillingProduct(ctx, db, key)
	if err != nil {
		return "Boost"
	}
	return p.Name
}

func notifyBoostNotStarted(ctx context.Context, tx repos.DBTX, b repos.BoostRow, reason string) error {
	return notifyBoost(ctx, tx, b, emailtpl.BoostNotStarted, "not_started", "Your boost didn't start", reason,
		map[string]string{"Reason": reason})
}

// --- Fulfilment ---

// granted acts on a new boost entitlement inside the fulfilment (or admin
// grant) transaction: one boost row per entitlement, with the creative
// snapshot, in pending_approval; or in needs_refund (staff task, email) when
// the listing stopped being eligible after checkout. A payment is never
// dropped. strict refuses instead (admin grants).
func (s *BoostService) granted(ctx context.Context, tx pgx.Tx, ent models.Entitlement, entID uuid.UUID, product models.BillingProduct, paidCents int64, strict bool) error {
	if !product.IsBoost() || ent.SubjectType != models.SubjectListing {
		return nil
	}
	now := s.now()
	// The product was deleted (or never listed) between checkout and payment:
	// no boost row can hang off it, so the refund goes to staff as a task
	// about the seller. A payment is never dropped silently.
	orphan := func(why string) error {
		s.logger.ErrorContext(ctx, "boost paid for a product that can't take it", "entitlement", entID, "why", why)
		if err := repos.AddSystemAudit(ctx, tx, "boost.payment_without_listing", "entitlement", entID,
			map[string]any{"productId": ent.SubjectID, "paidCents": paidCents, "why": why}); err != nil {
			return err
		}
		if paidCents <= 0 {
			return nil
		}
		pi, err := repos.BoostPaymentIntent(ctx, tx, entID)
		if err != nil {
			return err
		}
		return repos.InsertUserTask(ctx, tx, models.TaskBoostRefund, ent.UserID, fmt.Sprintf(
			"Boost %s paid, but %s. Refund %s in Stripe (payment %s, entitlement %s).",
			product.Name, why, formatPrice(paidCents, product.Currency), pi, entID))
	}
	if _, _, err := repos.LockProductOwner(ctx, tx, ent.SubjectID); errors.Is(err, repos.ErrNotFound) {
		return orphan("the product was deleted before the payment arrived")
	} else if err != nil {
		return err
	}
	el, listing, err := boostEligibility(ctx, tx, ent.SubjectID, false)
	if err != nil {
		return err
	}
	if listing.ListingID == uuid.Nil {
		return orphan("the product has no listing")
	}
	if strict && !el.Eligible {
		return boostUnavailable(el.Reason, el.Message)
	}
	row := repos.BoostRow{
		ID: uuid.New(), EntitlementID: entID, ProductID: ent.SubjectID, ListingID: listing.ListingID, UserID: ent.UserID,
		PackageKey: product.Key, PriceCents: max(paidCents, 0), MediaBudgetCents: product.MediaBudgetCents(),
		Currency: strings.ToUpper(product.Currency), DurationDays: product.DurationDays(), MinReach: product.MinReach(),
		Status: models.BoostPendingApproval,
		Creative: models.BoostCreative{Version: 1, TemplateVersion: boostTemplateVersion, Shown: []string{},
			Images: map[string]string{}},
	}
	problem := ""
	if checkBoostProduct(product) != nil {
		problem = "The boost package is not set up correctly."
		row.MediaBudgetCents, row.DurationDays = max(row.MediaBudgetCents, 1), max(row.DurationDays, 1)
	}
	if problem == "" && !el.Eligible {
		problem = el.Message
	}
	if problem == "" {
		// The anonymous masked view (rule 1). Not visible means not eligible.
		d, err := s.listings.Detail(ctx, listing.ListingID, nil)
		var ae *apierr.Error
		switch {
		case errors.As(err, &ae) && ae.Status == http.StatusNotFound:
			problem = "The listing is not public."
		case err != nil:
			return err
		default:
			row.Creative = newBoostCreative(d, 1)
			row.Creative.LogoKey = s.snapshotLogo(ctx, row.ID, ent.SubjectID, row.Creative.Inputs.ShowLogo)
		}
	}
	if problem != "" {
		row.Status, row.EndedAt, row.EndReason, row.ReviewNote = models.BoostNeedsRefund, &now, boostCauseNotStarted, problem
		flagRefund(&row, boostCauseNotStarted, now)
	}
	id, err := repos.InsertBoost(ctx, tx, row)
	if err != nil {
		return err
	}
	row.ID = id
	if err := repos.AddSystemAudit(ctx, tx, "boost."+row.Status, "boost", id, map[string]any{
		"entitlementId": entID, "packageKey": product.Key, "priceCents": row.PriceCents, "reason": problem,
	}); err != nil {
		return err
	}
	if problem != "" {
		if row.RefundCents > 0 {
			if err := boostRefundTaskWith(ctx, tx, row, fmt.Sprintf("Boost paid but can't run (%s). Refund %s in Stripe.",
				problem, formatPrice(row.RefundCents, row.Currency))); err != nil {
				return err
			}
		}
		return notifyBoostNotStarted(ctx, tx, row, problem)
	}
	return notifyBoost(ctx, tx, row, emailtpl.BoostReviewReady, "v1", "Your ad is ready to review",
		"Approve it in Studio so it can run.", nil)
}

// boostCharged notes a Stripe refund on a boost's payment: the refund task
// shows what is still owed (closed once nothing is). A full refund ends a
// boost that is still active.
func boostCharged(ctx context.Context, tx pgx.Tx, paymentIntent string, refundedCents int64, full bool) error {
	ids, err := repos.RecordBoostRefund(ctx, tx, paymentIntent, refundedCents)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, id := range ids {
		b, err := repos.LockBoost(ctx, tx, id)
		if err != nil {
			return err
		}
		if !full || !slices.Contains(models.BoostActiveStatuses, b.Status) {
			if err := boostRefundTaskWith(ctx, tx, b, ""); err != nil {
				return err
			}
			continue
		}
		hadCampaign := b.Status == models.BoostScheduled || b.Status == models.BoostRunning || b.Status == models.BoostPaused
		b, err = transitionBoost(ctx, tx, id, boostChange{to: models.BoostCancelled, reason: boostCauseRefunded,
			apply: func(b *repos.BoostRow) error {
				b.EndedAt, b.EndReason = &now, boostCauseRefunded
				b.RefundReason, b.RefundCents, b.RefundFlaggedAt = boostCauseRefunded, 0, nil
				setDesired(b, boostDesiredStopped)
				return nil
			}})
		if err != nil {
			return err
		}
		if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostRefund, models.TaskBoostPause,
			models.TaskBoostResume, models.TaskBoostReview}, "the payment was refunded in full"); err != nil {
			return err
		}
		if hadCampaign && b.Fulfilment != models.BoostMetaAPI {
			if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostStop, b.ID, b.ListingID,
				"Stop campaign "+boostCampaignName(b.ID)+" in Ads Manager: the payment was refunded."); err != nil {
				return err
			}
		}
	}
	return nil
}
