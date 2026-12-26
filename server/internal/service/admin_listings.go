package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

var errAdminListingNotFound = apierr.NotFound("Listing not found.")

// AuthorizeStaff allows admin and support. It returns the caller's role, which
// the role is re-read from the database on every call.
func (s *AdminService) AuthorizeStaff(ctx context.Context, userID uuid.UUID) (string, error) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return "", apierr.Unauthorized("Your session has expired. Please log in again.")
	}
	if err != nil {
		return "", err
	}
	if user.PlatformRole != models.RoleAdmin && user.PlatformRole != models.RoleSupport {
		return "", apierr.Forbidden("You need the support or admin role to do that.")
	}
	return user.PlatformRole, nil
}

// AdminListingQuery is the staff table's filter.
type AdminListingQuery struct {
	Status   string
	Query    string
	SellerID *uuid.UUID
	Flagged  bool
	Cursor   string
	Sort     repos.AdminSort
}

var listingStatuses = []string{
	models.ListingDraft, models.ListingPendingReview, models.ListingPublished, models.ListingUnderOffer,
	models.ListingEnded, models.ListingSold, models.ListingWithdrawn, models.ListingRemoved,
}

// Listings lists every listing in any state. Support and admin may read it.
func (s *AdminService) Listings(ctx context.Context, actorID uuid.UUID, q AdminListingQuery) (models.AdminListingPage, error) {
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return models.AdminListingPage{}, err
	}
	if q.Status != "" && !slices.Contains(listingStatuses, q.Status) {
		return models.AdminListingPage{}, apierr.Validation("Unknown listing status.")
	}
	if q.Sort.Column != "" && !repos.ValidAdminListingSort(q.Sort.Column) {
		return models.AdminListingPage{}, apierr.Validation("Listings can't be sorted by that column.")
	}
	return repos.AdminListings(ctx, s.pool, repos.AdminListingFilter{
		Status: q.Status, Query: strings.TrimSpace(q.Query), SellerID: q.SellerID, Flagged: q.Flagged, Cursor: q.Cursor, Sort: q.Sort,
	})
}

// ListingDetail returns one listing with its history, offers, deals, NDAs and flags.
func (s *AdminService) ListingDetail(ctx context.Context, actorID, listingID uuid.UUID) (models.AdminListingDetail, error) {
	role, err := s.AuthorizeStaff(ctx, actorID)
	if err != nil {
		return models.AdminListingDetail{}, err
	}
	d, err := repos.AdminListingDetail(ctx, s.pool, listingID)
	if errors.Is(err, repos.ErrNotFound) {
		return d, errAdminListingNotFound
	}
	if err != nil {
		return d, err
	}
	d.CanAct = role == models.RoleAdmin
	d.Promotion, err = repos.GetListingPromotion(ctx, s.pool, listingID)
	return d, err
}

// QueueCounts are the open items shown on the admin navigation.
type QueueCounts struct {
	PendingReview int `json:"pendingReview"`
	OpenFlags     int `json:"openFlags"`
	OpenDisputes  int `json:"openDisputes"`
	OpenReports   int `json:"openReports"`
	// OpenReviewReports counts reviews reported and not yet decided.
	OpenReviewReports int `json:"openReviewReports"`
	// BoostsToReview are boosts waiting for staff's approval; BoostsNeedRefund
	// have a flagged refund not yet issued in Stripe (epic 32).
	BoostsToReview   int `json:"boostsToReview"`
	BoostsNeedRefund int `json:"boostsNeedRefund"`
}

// Queues counts what staff have waiting.
func (s *AdminService) Queues(ctx context.Context, actorID uuid.UUID) (QueueCounts, error) {
	var c QueueCounts
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return c, err
	}
	var err error
	if c.PendingReview, err = repos.PendingReviewCount(ctx, s.pool); err != nil {
		return c, err
	}
	if c.OpenFlags, err = repos.OpenListingFlagCount(ctx, s.pool); err != nil {
		return c, err
	}
	if c.OpenDisputes, err = repos.OpenDisputeCount(ctx, s.pool); err != nil {
		return c, err
	}
	if c.OpenReports, err = repos.OpenMessageReportCount(ctx, s.pool); err != nil {
		return c, err
	}
	if c.OpenReviewReports, err = repos.OpenReviewReportCount(ctx, s.pool); err != nil {
		return c, err
	}
	c.BoostsToReview, c.BoostsNeedRefund, err = repos.BoostQueueCounts(ctx, s.pool)
	return c, err
}

// RemoveListingInput is a take-down.
type RemoveListingInput struct {
	Reason       string `json:"reason"`
	NotifySeller bool   `json:"notifySeller"`
	Force        bool   `json:"force"`
	// PlatformFault flags a paid listing plan for refund; plans are otherwise
	// not refundable once published.
	PlatformFault bool `json:"platformFault"`
}

func studioListingPath(productID uuid.UUID) string { return "/studio/listings/" + productID.String() }

// RemoveListing takes a listing off the marketplace. Pending offers are
// declined and the bids on an auction are voided (bidders of a live auction
// are emailed). Under offer it needs force, which also cancels a deal that is
// still before funding; a deal further along must go through disputes.
func (s *AdminService) RemoveListing(ctx context.Context, actorID, listingID uuid.UUID, in RemoveListingInput) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	reason := strings.TrimSpace(in.Reason)
	if err := checkLen("Reason", reason, 1, 2000); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The deal before its listing, the order the deal room uses.
		if _, _, err := repos.ActiveDealOnListing(ctx, tx, listingID); err != nil && !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		}
		if err != nil {
			return err
		}
		in.Reason = reason
		return removeListingTx(ctx, tx, actorID, l, in, false)
	})
}

// dealCancellableOnRemoval says whether staff removal may cancel a deal in
// this status: only before the buyer can fund it.
func dealCancellableOnRemoval(status string) bool {
	return status == models.DealAwaitingSignatures || status == models.DealLOI || status == models.DealDueDiligence
}

// removeListingTx is RemoveListing inside the caller's transaction, with the
// listing locked (and its deal before it, when one is open). bySuspension marks
// a removal made by suspending the seller, so reinstatement can restore it. A
// zero actorID is the platform itself (removeIfSellerGone).
func removeListingTx(ctx context.Context, tx pgx.Tx, actorID uuid.UUID, l repos.ListingModeration, in RemoveListingInput, bySuspension bool) error {
	reason, listingID := in.Reason, l.ID
	cancelledDeal := uuid.Nil
	switch l.Status {
	case models.ListingDraft, models.ListingPendingReview, models.ListingPublished, models.ListingEnded:
	case models.ListingUnderOffer:
		if !in.Force {
			return apierr.Conflict("This listing is under offer. Removing it cancels the deal in progress: confirm to force it.")
		}
		dealID, status, err := repos.ActiveDealOnListing(ctx, tx, listingID)
		if err != nil && !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		if err == nil {
			if !dealCancellableOnRemoval(status) {
				return apierr.Conflict("A deal on this listing is already past signing. Handle it through the dispute process instead.")
			}
			if err := repos.CancelDeal(ctx, tx, dealID); err != nil {
				return err
			}
			if err := repos.AddDealEvent(ctx, tx, dealID, &actorID, "cancelled_by_staff", map[string]any{"reason": reason}); err != nil {
				return err
			}
			cancelledDeal = dealID
		}
	default:
		return apierr.Conflict("A listing that is " + l.Status + " can't be removed.")
	}

	declined, err := repos.DeclinePendingOffers(ctx, tx, listingID)
	if err != nil {
		return err
	}
	for _, o := range declined {
		if err := notifyOffer(ctx, tx, offerEvent{
			key: emailtpl.OfferDeclined, offerID: o.ID, listingID: listingID, buyerID: o.BuyerID,
			sellerID: l.SellerID, amount: moneyIn(o.AmountCents, o.Currency),
		}); err != nil {
			return err
		}
	}
	voidedBidders := 0
	if l.ListingType == models.ListingTypeAuction {
		bidders, err := repos.VoidListingBids(ctx, tx, listingID, repos.BidVoidListingRemoved)
		if err != nil {
			return err
		}
		voidedBidders = len(bidders)
		// Only a live auction's bids still stood; after it ended the winner (if
		// any) is told through the deal, and the rest had already lost.
		if l.Status == models.ListingPublished {
			for _, b := range bidders {
				if err := notifyAuctionCancelled(ctx, tx, listingID, l.Currency, b); err != nil {
					return err
				}
			}
		}
	}
	if cancelledDeal != uuid.Nil {
		if err := notifyDeal(ctx, tx, cancelledDeal, dealNote{
			key: emailtpl.DealCancelled, to: []string{"buyer", "seller"},
			title: "{Listing}: the deal was cancelled", body: "Product Exit removed the listing.",
		}); err != nil {
			return err
		}
	}
	refundDue := false
	if in.PlatformFault {
		if refundDue, err = repos.MarkPlanRefundDue(ctx, tx, listingID); err != nil {
			return err
		}
	}
	if err := repos.MarkListingRemoved(ctx, tx, listingID, actorID, reason); err != nil {
		return err
	}
	// Take down the listing's posts on Product Exit's social pages (32.A2).
	if err := repos.RequestSocialDeletion(ctx, tx, listingID, "listing removed"); err != nil {
		return err
	}
	// An admin promotion ends with the listing (it never comes back on restore).
	if _, err := repos.EndListingPromotion(ctx, tx, listingID, nil, "removed"); err != nil {
		return err
	}
	// End its boost: no refund for a moderation removal or a suspension (32.B7).
	boostCause := boostCauseRemoved
	if bySuspension {
		boostCause = boostCauseSuspended
	}
	if err := boostsListingGone(ctx, tx, listingID, boostCause); err != nil {
		return err
	}
	if bySuspension {
		if err := repos.MarkListingSuspensionRemoved(ctx, tx, listingID); err != nil {
			return err
		}
	}
	audit := func(data map[string]any) error {
		if actorID == uuid.Nil {
			return repos.AddSystemAudit(ctx, tx, "listing.removed", "listing", listingID, data)
		}
		return repos.AddAudit(ctx, tx, actorID, "listing.removed", "listing", listingID, data)
	}
	if err := audit(map[string]any{
		"reason": reason, "from": l.Status, "forced": in.Force, "declinedOffers": len(declined),
		"cancelledDeal": cancelledDeal != uuid.Nil, "notifySeller": in.NotifySeller,
		"platformFault": in.PlatformFault, "planRefundDue": refundDue, "voidedBidders": voidedBidders,
		"bySuspension": bySuspension,
	}); err != nil {
		return err
	}
	if !in.NotifySeller {
		return nil
	}
	return enqueue(ctx, tx, notice{
		userID: l.SellerID, key: emailtpl.ListingRemoved, dedupe: listingID.String() + eventSuffix(),
		path: studioListingPath(l.ProductID), title: l.ProductName + " was removed", body: reason,
		data: map[string]string{"Listing": l.ProductName, "Reason": reason},
	})
}

// notifyAuctionCancelled tells a bidder their bids on a removed auction no
// longer stand. The listing name follows the bidder's NDA view.
func notifyAuctionCancelled(ctx context.Context, tx repos.DBTX, listingID uuid.UUID, currency string, b repos.BidRow) error {
	name, err := shownName(ctx, tx, listingID, b.BidderID)
	if err != nil {
		return err
	}
	yours := moneyIn(b.AmountCents, currency).String()
	return enqueue(ctx, tx, notice{
		userID: b.BidderID, key: emailtpl.AuctionCancelled, dedupe: listingID.String() + ":" + b.BidderID.String() + eventSuffix(),
		path: "/listings", title: "The auction for " + name + " was cancelled",
		body: "Your bid of " + yours + " no longer stands.",
		data: map[string]string{"Listing": name, "YourBid": yours},
	})
}

// RestoreListing returns a removed listing to draft. The seller publishes it
// again, so readiness and review are checked afresh.
func (s *AdminService) RestoreListing(ctx context.Context, actorID, listingID uuid.UUID) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		}
		if err != nil {
			return err
		}
		if l.Status != models.ListingRemoved {
			return apierr.Conflict("Only a removed listing can be restored.")
		}
		if err := repos.MarkListingRestored(ctx, tx, listingID); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "listing.restored", "listing", listingID, nil); err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: l.SellerID, key: emailtpl.ListingRestored, dedupe: listingID.String() + eventSuffix(),
			path: studioListingPath(l.ProductID), title: l.ProductName + " was restored", body: "It is a draft again.",
			data: map[string]string{"Listing": l.ProductName},
		})
	})
}

// requireSellerCanList refuses to put a listing on the market when its owner is
// deleted, waiting to be deleted, or suspended. listingWentLive calls it, so
// every path that publishes one is covered.
func requireSellerCanList(ctx context.Context, db repos.DBTX, listingID uuid.UUID) error {
	s, err := repos.ListingSellerStanding(ctx, db, listingID)
	if err != nil {
		return err
	}
	switch {
	case s.Deleted:
		return apierr.Conflict("This listing can't go live: the seller's account was deleted.")
	case s.Suspended:
		return apierr.Conflict("This listing can't go live: the seller's account is suspended.")
	case s.DeletionScheduled:
		return apierr.Conflict("This listing can't go live: the seller's account is scheduled for deletion. Logging in again cancels that.")
	}
	return nil
}

// ApproveListing publishes a listing waiting in the review queue.
func (s *AdminService) ApproveListing(ctx context.Context, actorID, listingID uuid.UUID) error {
	return s.ApproveReviewedListing(ctx, actorID, listingID, nil)
}

// ApproveReviewedListing is ApproveListing for the submission the reviewer
// read: submittedAt is that listing's submittedAt, which every seller edit in
// review moves on, and a different one is refused. Nil approves it as it is now.
func (s *AdminService) ApproveReviewedListing(ctx context.Context, actorID, listingID uuid.UUID, submittedAt *time.Time) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		}
		if err != nil {
			return err
		}
		if l.Status != models.ListingPendingReview {
			return apierr.Conflict("This listing isn't waiting for review.")
		}
		if err := requireSellerCanList(ctx, tx, listingID); err != nil {
			return err
		}
		if isChannel, err := repos.ListingIsChannel(ctx, tx, listingID); err != nil {
			return err
		} else if isChannel {
			if err := requireChannelListings(ctx, tx); err != nil {
				return err
			}
		}
		if submittedAt != nil {
			if same, err := repos.ReviewedSubmission(ctx, tx, listingID, *submittedAt); err != nil {
				return err
			} else if !same {
				return apierr.Conflict("The seller changed this listing since you opened it. Reload it and review the new version.")
			}
		}
		if err := repos.ApproveListing(ctx, tx, listingID); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "listing.approved", "listing", listingID, nil); err != nil {
			return err
		}
		if err := enqueue(ctx, tx, notice{
			userID: l.SellerID, key: emailtpl.ListingApproved, dedupe: listingID.String() + eventSuffix(),
			path: listingPath(listingID), title: l.ProductName + " is live", body: "A reviewer approved your listing.",
			data: map[string]string{"Listing": l.ProductName},
		}); err != nil {
			return err
		}
		return listingWentLive(ctx, tx, listingID)
	})
}

// RequestListingChanges sends a listing in review back to draft with a note.
func (s *AdminService) RequestListingChanges(ctx context.Context, actorID, listingID uuid.UUID, note string) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 1, 2000); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		}
		if err != nil {
			return err
		}
		if l.Status != models.ListingPendingReview {
			return apierr.Conflict("This listing isn't waiting for review.")
		}
		if err := repos.RequestListingChanges(ctx, tx, listingID, note); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "listing.changes_requested", "listing", listingID, map[string]any{"note": note}); err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: l.SellerID, key: emailtpl.ListingChangesRequested, dedupe: listingID.String() + eventSuffix(),
			path: studioListingPath(l.ProductID), title: "Changes needed on " + l.ProductName, body: plainPreview(note, 140),
			data: map[string]string{"Listing": l.ProductName, "Note": note},
		})
	})
}

// ResolveListingFlag dismisses or actions an open flag.
func (s *AdminService) ResolveListingFlag(ctx context.Context, actorID, flagID uuid.UUID, status, note string) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	if status != "dismissed" && status != "actioned" {
		return apierr.Validation("Status must be dismissed or actioned.")
	}
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 0, 2000); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listingID, err := repos.ResolveListingFlag(ctx, tx, flagID, actorID, status, note)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Flag not found, or already closed.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "listing.flag_"+status, "listing", listingID,
			map[string]any{"flagId": flagID, "note": note})
	})
}

// ReportListing lets a signed-in user flag a listing for staff, once each.
func (s *ListingService) ReportListing(ctx context.Context, userID, listingID uuid.UUID, reason, detail string) error {
	if !slices.Contains(models.UserFlagReasons, reason) {
		return apierr.Validation("Choose a reason for the report.")
	}
	detail = strings.TrimSpace(detail)
	if err := checkLen("Details", detail, 0, 2000); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && models.ListingHidden(l.Status)) {
			return errListingNotFound
		}
		if err != nil {
			return err
		}
		if l.SellerID == userID {
			return apierr.Forbidden("You can't report your own listing.")
		}
		added, err := repos.InsertListingFlag(ctx, tx, listingID, "user", reason, detail, &userID)
		if err != nil {
			return err
		}
		if !added {
			return apierr.Conflict("You already reported this listing.")
		}
		return nil
	})
}
