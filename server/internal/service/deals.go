package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// dealActivityLimit is far above what a deal gathers: it only bounds the
// response, since nothing loads older entries.
const dealActivityLimit = 2000

var (
	errDealNotFound = apierr.NotFound("Deal not found.")
	errItemNotFound = apierr.NotFound("Handover item not found.")
	errDealPaused   = apierr.Conflict("This deal is paused while an issue is open.")

	errAgreementNoText = apierr.Conflict("This agreement has no text yet, so it can't be signed. Reload the deal room.")
)

// DealService runs the deal room. Every transition happens here, inside a
// transaction holding a row lock on the deal, and is written to deal_events.
type DealService struct {
	pool *pgxpool.Pool
	// escrow reports whether Escrow.com funding is configured and the site
	// that transaction links point to. NewEscrowService sets it.
	escrow func() (available bool, webBase string)
	// blockPlaceholders refuses signatures on documents with template blanks.
	blockPlaceholders bool
}

// NewDealService creates a DealService.
func NewDealService(pool *pgxpool.Pool) *DealService {
	return &DealService{pool: pool, escrow: func() (bool, string) { return false, escrowcom.ProductionWeb }}
}

func (s *DealService) withEscrow(fn func() (bool, string)) { s.escrow = fn }

// List returns the user's deals as buyer or seller.
func (s *DealService) List(ctx context.Context, userID uuid.UUID) ([]models.DealSummary, error) {
	return repos.DealsForUser(ctx, s.pool, userID)
}

// Get returns the deal room for a party to the deal.
func (s *DealService) Get(ctx context.Context, userID, dealID uuid.UUID) (models.Deal, error) {
	d, err := repos.GetDeal(ctx, s.pool, dealID)
	if errors.Is(err, repos.ErrNotFound) {
		return d, errDealNotFound
	}
	if err != nil {
		return d, err
	}
	role, ok := partyRole(d, userID)
	if !ok {
		return d, errDealNotFound // non-parties can't learn the deal exists
	}
	if slices.Contains(repairableStatuses, d.Status) {
		n, err := repos.EmptyAgreementCount(ctx, s.pool, dealID)
		if err != nil {
			return d, err
		}
		if n > 0 {
			if err := s.repairAgreements(ctx, dealID); err != nil {
				return d, err
			}
			if d, err = repos.GetDeal(ctx, s.pool, dealID); err != nil {
				return d, err
			}
		}
	}
	d.ViewerRole = role
	d.CaseStudyConsent = caseStudyConsentFor(d, role)
	return s.assemble(ctx, d, dealActivityLimit)
}

// StaffDeal returns the deal room for support staff, read-only. The caller
// has already checked the role and must record the view in the audit log.
func (s *DealService) StaffDeal(ctx context.Context, dealID uuid.UUID) (models.Deal, error) {
	d, err := repos.GetDeal(ctx, s.pool, dealID)
	if errors.Is(err, repos.ErrNotFound) {
		return d, errDealNotFound
	}
	if err != nil {
		return d, err
	}
	d.ViewerRole = "staff"
	return s.assemble(ctx, d, dealActivityLimit)
}

// assemble fills in everything a deal room shows beyond the deal's own row.
func (s *DealService) assemble(ctx context.Context, d models.Deal, activityLimit int) (models.Deal, error) {
	var err error
	dealID := d.ID
	d.FeeCents = feeCents(d.AmountCents, d.FeeBps)
	if d.FundedAt != nil && d.Status != models.DealCompleted && d.Status != models.DealRefunded {
		d.EscrowHeldCents = d.EscrowCents()
	}
	if d.InspectionStartedAt != nil {
		ends := d.InspectionStartedAt.Add(time.Duration(d.InspectionDays) * 24 * time.Hour)
		d.InspectionEndsAt = &ends
	}
	if d.Items, err = repos.HandoverItems(ctx, s.pool, dealID); err != nil {
		return d, err
	}
	if d.Agreements, err = repos.Agreements(ctx, s.pool, dealID); err != nil {
		return d, err
	}
	for i := range d.Agreements {
		d.Agreements[i].Blanks = findBlanks(d.Agreements[i].Body)
		d.Agreements[i].DocumentHash = documentHash(d.Agreements[i].Body)
	}
	if d.AgreementFields, err = agreementFields(ctx, s.pool, d, d.Agreements); err != nil {
		return d, err
	}
	d.BlanksBlockSigning = s.blockPlaceholders
	if err = fillLOI(ctx, s.pool, &d); err != nil {
		return d, err
	}
	if d.Activity, err = repos.DealActivity(ctx, s.pool, dealID, activityLimit); err != nil {
		return d, err
	}
	if d.OpenIssue, err = repos.OpenIssue(ctx, s.pool, dealID); err != nil {
		return d, err
	}
	available, webBase := s.escrow()
	d.EscrowAvailable = available
	e, err := repos.LatestEscrow(ctx, s.pool, dealID)
	switch {
	case errors.Is(err, repos.ErrNotFound):
		return d, nil
	case err != nil:
		return d, err
	}
	d.Escrow = &models.Escrow{
		Provider:      e.Provider,
		TransactionID: e.ProviderRef,
		Reference:     e.Reference,
		Status:        e.Status,
		BuyerAgreed:   e.BuyerAgreed,
		SellerAgreed:  e.SellerAgreed,
		URL:           escrowcom.TransactionURL(webBase, e.ProviderRef),
		SyncedAt:      e.SyncedAt,
		CreatedAt:     e.CreatedAt,
	}
	return d, nil
}

// SignAgreement records the caller's signature; when every agreement is
// signed by both parties the deal moves to awaiting funding. Every agreement
// requires the name they type and consent to sign electronically, and one with
// no text can't be signed.
func (s *DealService) SignAgreement(ctx context.Context, userID, dealID uuid.UUID, kind string, signing Signing) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	if !models.Valid(kind, models.AllAgreementKinds) {
		return models.Deal{}, apierr.NotFound("Agreement not found.")
	}
	if err := signing.checkConsent(); err != nil {
		return models.Deal{}, err
	}
	signedName, err := signatureName(signing.SignedName)
	if err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if d.Status != models.DealAwaitingSignatures {
			return apierr.Conflict("Agreements can only be signed before funding.")
		}
		if !models.Valid(kind, models.AgreementKindsFor(d.SaleType)) {
			return apierr.NotFound("Agreement not found.")
		}
		// The letter of intent can have raised the price since the buyer's offer was checked.
		if role == "buyer" {
			if err := requireIdentityForAmount(ctx, tx, userID, d.AmountCents, d.Currency); err != nil {
				return err
			}
		}
		if err := requireStepUp(ctx, tx, userID, moneyIn(d.AmountCents, d.Currency)); err != nil {
			return err
		}
		agreements, err := repos.Agreements(ctx, tx, dealID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(agreements, func(a models.Agreement) bool { return a.Kind == kind })
		if i < 0 {
			return apierr.NotFound("Agreement not found.")
		}
		if strings.TrimSpace(agreements[i].Body) == "" {
			return errAgreementNoText
		}
		signed, err := repos.SignAgreement(ctx, tx, dealID, kind, role == "buyer", signedName)
		if err != nil {
			return err
		}
		if !signed {
			return apierr.Conflict("You already signed this agreement.")
		}
		if err := recordSignature(ctx, tx, s.blockPlaceholders, userID, signedName, signing, signedDocument{
			subject: models.SignatureDealAgreement, dealID: &dealID, agreementKind: kind, role: role, text: agreements[i].Body,
		}); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventAgreementSigned,
			map[string]any{"agreement": kind, "role": role}); err != nil {
			return err
		}
		done, err := repos.AllAgreementsSigned(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !done {
			// Tell the other side, once, that they have agreements waiting.
			other := "buyer"
			if role == "buyer" {
				other = "seller"
			}
			return notifyDeal(ctx, tx, dealID, dealNote{
				key: emailtpl.DealAgreementsReady, to: []string{other},
				title: "Agreements are waiting for {Listing}", body: "The other side has signed. Review and sign yours.",
				byRole: map[string]map[string]string{
					"buyer":  {"Next": "Review and sign your agreements so funding can start."},
					"seller": {"Next": "Review and sign your agreements so funding can start."},
				},
			})
		}
		now := time.Now()
		if err := repos.UpdateDeal(ctx, tx, dealID, repos.DealUpdate{
			Status: models.DealAwaitingFunding, AgreementsSignedAt: &now}); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, nil, models.EventAgreementsComplete, nil); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealAwaitingFunding, to: []string{"buyer", "seller"},
			title: "Agreements signed for {Listing}", body: "Funding escrow is the next step.",
			byRole: map[string]map[string]string{
				"buyer":  {"Next": "Fund the deal through Escrow.com to start the handover."},
				"seller": {"Next": "The buyer will fund the deal through Escrow.com next. You'll hear when it is secured."},
			},
		})
	})
}

// MarkSent is the seller saying an asset has been transferred.
func (s *DealService) MarkSent(ctx context.Context, userID, dealID, itemID uuid.UUID, note string) (models.Deal, error) {
	if err := checkLen("Note", note, 0, 500); err != nil {
		return models.Deal{}, err
	}
	return s.itemTransition(ctx, userID, dealID, itemID, "seller", func(tx pgx.Tx, d models.Deal, it models.HandoverItem) error {
		if d.Status != models.DealHandover {
			return apierr.Conflict("Assets can be sent once escrow is funded.")
		}
		if it.ConfirmedAt != nil {
			return apierr.Conflict("The buyer already confirmed this item.")
		}
		if err := requireCleanText(changedText(it.SellerNote, &note)); err != nil {
			return err
		}
		if err := repos.SetItemSent(ctx, tx, itemID, true, note); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventItemSent, map[string]any{"title": it.Title}); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealHandoverItemSent, to: []string{"buyer"}, suffix: ":" + itemID.String() + eventSuffix(),
			title: it.Title + " was sent for {Listing}", body: "Check it and confirm receipt.",
			extra: map[string]string{"Item": it.Title},
		})
	})
}

// Unsend retracts the seller's "sent" mark before the buyer confirms.
func (s *DealService) Unsend(ctx context.Context, userID, dealID, itemID uuid.UUID) (models.Deal, error) {
	return s.itemTransition(ctx, userID, dealID, itemID, "seller", func(tx pgx.Tx, d models.Deal, it models.HandoverItem) error {
		if d.Status != models.DealHandover || it.SentAt == nil || it.ConfirmedAt != nil {
			return apierr.Conflict("Only sent, unconfirmed items can be retracted.")
		}
		if err := repos.SetItemSent(ctx, tx, itemID, false, ""); err != nil {
			return err
		}
		return repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventItemUnsent, map[string]any{"title": it.Title})
	})
}

// Confirm is the buyer confirming receipt. Confirming the last item starts
// the inspection window.
func (s *DealService) Confirm(ctx context.Context, userID, dealID, itemID uuid.UUID) (models.Deal, error) {
	return s.itemTransition(ctx, userID, dealID, itemID, "buyer", func(tx pgx.Tx, d models.Deal, it models.HandoverItem) error {
		if d.Status != models.DealHandover {
			return apierr.Conflict("Items can be confirmed during the handover.")
		}
		if it.SentAt == nil {
			return apierr.Conflict("The seller hasn't sent this item yet.")
		}
		if it.ConfirmedAt != nil {
			return apierr.Conflict("You already confirmed this item.")
		}
		return s.confirmItem(ctx, tx, userID, dealID, d, it, models.EventItemConfirmed, nil)
	})
}

// confirmItem marks an item confirmed, records the event, tells the seller,
// and starts the inspection when it was the last one. The buyer confirming by
// hand and a verified transfer both come through here.
func (s *DealService) confirmItem(ctx context.Context, tx pgx.Tx, userID, dealID uuid.UUID, d models.Deal, it models.HandoverItem, kind string, extra map[string]any) error {
	data := map[string]any{"title": it.Title}
	for k, v := range extra {
		data[k] = v
	}
	if err := repos.SetItemConfirmed(ctx, tx, it.ID, true); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, dealID, &userID, kind, data); err != nil {
		return err
	}
	if err := notifyDeal(ctx, tx, dealID, dealNote{
		key: emailtpl.DealHandoverItemConfirmed, to: []string{"seller"}, suffix: ":" + it.ID.String() + eventSuffix(),
		title: it.Title + " was confirmed for {Listing}", body: "The buyer confirmed they received it.",
		extra: map[string]string{"Item": it.Title},
	}); err != nil {
		return err
	}
	left, err := repos.UnconfirmedItemCount(ctx, tx, dealID)
	if err != nil || left > 0 {
		return err
	}
	now := time.Now()
	if err := repos.UpdateDeal(ctx, tx, dealID, repos.DealUpdate{Status: models.DealInspection, InspectionStartedAt: &now}); err != nil {
		return err
	}
	ends := now.Add(time.Duration(d.InspectionDays) * 24 * time.Hour)
	if err := repos.AddDealEvent(ctx, tx, dealID, nil, models.EventInspectionStarted,
		map[string]any{"endsAt": ends, "days": d.InspectionDays}); err != nil {
		return err
	}
	return notifyDeal(ctx, tx, dealID, dealNote{
		key: emailtpl.DealInspectionStarted, to: []string{"buyer", "seller"}, suffix: eventSuffix(),
		title: "Inspection started for {Listing}", body: fmt.Sprintf("The inspection period is %d days.", d.InspectionDays),
		extra: map[string]string{"Days": strconv.Itoa(d.InspectionDays)},
		byRole: map[string]map[string]string{
			"buyer":  {"Next": "Check everything you received. Raise an issue before it ends if something is wrong."},
			"seller": {"Next": "The buyer is checking the handover. Payment is released when they accept or the period ends."},
		},
	})
}

// Unconfirm undoes a confirmation. During inspection this reopens the
// handover and stops the inspection clock.
func (s *DealService) Unconfirm(ctx context.Context, userID, dealID, itemID uuid.UUID) (models.Deal, error) {
	return s.itemTransition(ctx, userID, dealID, itemID, "buyer", func(tx pgx.Tx, d models.Deal, it models.HandoverItem) error {
		if d.Status != models.DealHandover && d.Status != models.DealInspection {
			return apierr.Conflict("Confirmations can't be undone at this stage.")
		}
		if it.ConfirmedAt == nil {
			return apierr.Conflict("This item isn't confirmed.")
		}
		if err := repos.SetItemConfirmed(ctx, tx, itemID, false); err != nil {
			return err
		}
		if d.Status == models.DealInspection {
			if err := repos.UpdateDeal(ctx, tx, dealID, repos.DealUpdate{Status: models.DealHandover, ClearInspectionStarted: true}); err != nil {
				return err
			}
		}
		return repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventItemUnconfirmed, map[string]any{"title": it.Title})
	})
}

// PostMessage adds a message to the deal room.
func (s *DealService) PostMessage(ctx context.Context, userID, dealID uuid.UUID, body string) (models.Deal, error) {
	body = strings.TrimSpace(body)
	if err := checkLen("Message", body, 1, 4000); err != nil {
		return models.Deal{}, err
	}
	if err := requireCleanText(body); err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if err := requireNotBlockedInDeal(ctx, tx, d.Status, d.Buyer.ID, d.Seller.ID); err != nil {
			return err
		}
		if err := repos.AddMessage(ctx, tx, dealID, userID, body); err != nil {
			return err
		}
		other := "seller"
		if role == "seller" {
			other = "buyer"
		}
		// At most one notice an hour, so a conversation isn't an email per line.
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealMessage, to: []string{other}, suffix: ":" + time.Now().UTC().Format("2006010215"),
			title: "New message in your {Listing} deal", body: "Open the deal room to read it and reply.",
		})
	})
}

// RaiseIssue opens a dispute, which pauses the deal and escrow.
func (s *DealService) RaiseIssue(ctx context.Context, userID, dealID uuid.UUID, reason string) (models.Deal, error) {
	reason = strings.TrimSpace(reason)
	if err := checkLen("Describe the issue", reason, 1, 4000); err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		switch d.Status {
		case models.DealCompleted, models.DealCancelled, models.DealRefunded:
			return apierr.Conflict("This deal is closed.")
		case models.DealDisputed:
			return apierr.Conflict("An issue is already open on this deal.")
		}
		if err := repos.OpenDispute(ctx, tx, dealID, userID, reason); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.Conflict("An issue is already open on this deal.")
			}
			return err
		}
		prev := d.Status
		if err := repos.UpdateDeal(ctx, tx, dealID, repos.DealUpdate{Status: models.DealDisputed, StatusBeforeDispute: &prev}); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventIssueRaised, map[string]any{"role": role}); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, userID, "deal.disputed", "deal", dealID, map[string]any{"from": prev}); err != nil {
			return err
		}
		other, opener := "seller", "The buyer"
		if role == "seller" {
			other, opener = "buyer", "The seller"
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealDisputeOpened, to: []string{other}, suffix: eventSuffix(),
			title: "An issue was opened on {Listing}", body: opener + " opened an issue. The deal is paused.",
			extra: map[string]string{"Opener": opener},
		})
	})
}

// transition locks the deal, checks the caller is a party, runs fn, and
// returns the refreshed deal room.
func (s *DealService) transition(ctx context.Context, userID, dealID uuid.UUID, fn func(tx pgx.Tx, d models.Deal, role string) error) (models.Deal, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDealNotFound
		}
		if err != nil {
			return err
		}
		role, ok := partyRole(d, userID)
		if !ok {
			return errDealNotFound
		}
		return fn(tx, d, role)
	})
	if err != nil {
		return models.Deal{}, err
	}
	return s.Get(ctx, userID, dealID)
}

// itemTransition is transition for a handover item action by one side.
func (s *DealService) itemTransition(ctx context.Context, userID, dealID, itemID uuid.UUID, wantRole string,
	fn func(tx pgx.Tx, d models.Deal, it models.HandoverItem) error) (models.Deal, error) {
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if d.Status == models.DealDisputed {
			return errDealPaused
		}
		if role != wantRole {
			return apierr.Forbidden("Only the " + wantRole + " can do that.")
		}
		it, err := repos.LockHandoverItem(ctx, tx, dealID, itemID)
		if errors.Is(err, repos.ErrNotFound) {
			return errItemNotFound
		}
		if err != nil {
			return err
		}
		return fn(tx, d, it)
	})
}

// caseStudyConsentFor is each party's consent to a success story, from the
// viewer's side of the deal.
func caseStudyConsentFor(d models.Deal, role string) models.CaseStudyConsent {
	seller, buyer := d.SellerConsentAt != nil, d.BuyerConsentAt != nil
	if role == "seller" {
		return models.CaseStudyConsent{Mine: seller, Theirs: buyer}
	}
	return models.CaseStudyConsent{Mine: buyer, Theirs: seller}
}

func partyRole(d models.Deal, userID uuid.UUID) (string, bool) {
	switch userID {
	case d.BuyerID:
		return "buyer", true
	case d.SellerID:
		return "seller", true
	default:
		return "", false
	}
}

// feeCents is the platform fee, rounded half up. Amounts are capped at
// MaxPriceCents, so the product cannot overflow int64.
func feeCents(amountCents int64, bps int) int64 {
	return (amountCents*int64(bps) + 5_000) / 10_000
}

// ResolveDispute records staff's decision on an open dispute and moves the
// deal. resume returns it to where it was; cancel ends a deal that was never
// funded and relists the listing; refer_to_escrow leaves a funded deal
// disputed until Escrow.com releases or refunds the money, which the escrow
// syncer mirrors. Staff never move escrow money from here. A dispute left open
// on a deal that has already ended is closed without touching the deal, whatever
// outcome was asked for.
func (s *DealService) ResolveDispute(ctx context.Context, staffID, disputeID uuid.UUID, outcome, note string) error {
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 1, 4000); err != nil {
		return err
	}
	switch outcome {
	case models.OutcomeResume, models.OutcomeCancel, models.OutcomeReferToEscrow:
	default:
		return apierr.Validation("Outcome must be resume, cancel, or refer_to_escrow.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The deal first, then its dispute: the escrow syncer closes a dispute
		// while it holds the deal.
		dealID, err := repos.DisputeDealID(ctx, tx, disputeID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDisputeNotFound
		}
		if err != nil {
			return err
		}
		d, err := repos.LockDeal(ctx, tx, dealID)
		if err != nil {
			return err
		}
		di, err := repos.LockDispute(ctx, tx, disputeID)
		if err != nil {
			return err
		}
		if di.Status != "open" {
			return apierr.Conflict("This dispute is already resolved.")
		}
		switch d.Status {
		case models.DealCompleted, models.DealRefunded:
			return closeEndedDispute(ctx, tx, staffID, d, disputeID, models.OutcomeReferToEscrow, note)
		case models.DealCancelled:
			return closeEndedDispute(ctx, tx, staffID, d, disputeID, models.OutcomeCancel, note)
		}
		if d.Status != models.DealDisputed || d.StatusBeforeDispute == nil {
			return apierr.Conflict("This deal is no longer disputed.")
		}
		funded := d.FundedAt != nil
		if _, err := repos.LiveEscrow(ctx, tx, d.ID); err == nil {
			funded = true // money is, or may be, with Escrow.com
		} else if !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		listing := "" // where a cancelled deal leaves the listing
		switch outcome {
		case models.OutcomeResume:
			if err := repos.UpdateDeal(ctx, tx, d.ID, repos.DealUpdate{Status: *d.StatusBeforeDispute}); err != nil {
				return err
			}
		case models.OutcomeCancel:
			if funded {
				return apierr.Conflict("This deal is funded, so it can't be cancelled here. Refer it to Escrow.com instead.")
			}
			if err := repos.UpdateDeal(ctx, tx, d.ID, repos.DealUpdate{Status: models.DealCancelled}); err != nil {
				return err
			}
			if listing, err = returnListing(ctx, tx, d); err != nil {
				return err
			}
		case models.OutcomeReferToEscrow:
			if !funded {
				return apierr.Conflict("Nothing is held in escrow for this deal. Resume or cancel it instead.")
			}
		}
		if err := repos.ResolveDispute(ctx, tx, disputeID, staffID, outcome, note); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, d.ID, &staffID, "dispute_resolved", map[string]any{"outcome": outcome, "note": note}); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, staffID, "deal.dispute_resolved", "deal", d.ID,
			map[string]any{"disputeId": disputeID, "outcome": outcome}); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, d.ID, dealNote{
			key: emailtpl.DealDisputeResolved, to: []string{"buyer", "seller"}, suffix: ":" + disputeID.String(),
			title: "The issue on {Listing} was resolved", body: disputeOutcomeText(outcome, listing),
			extra: map[string]string{"Outcome": disputeOutcomeText(outcome, listing), "Note": note},
		})
	})
}

// closeEndedDispute resolves a dispute whose deal has already ended, so it
// leaves the staff queue. Nothing about the deal or its listing changes.
func closeEndedDispute(ctx context.Context, tx pgx.Tx, staffID uuid.UUID, d models.Deal, disputeID uuid.UUID, outcome, note string) error {
	if err := repos.ResolveDispute(ctx, tx, disputeID, staffID, outcome, note); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, d.ID, &staffID, "dispute_resolved",
		map[string]any{"outcome": outcome, "note": note, "dealEnded": d.Status}); err != nil {
		return err
	}
	if err := repos.AddAudit(ctx, tx, staffID, "deal.dispute_resolved", "deal", d.ID,
		map[string]any{"disputeId": disputeID, "outcome": outcome, "dealEnded": d.Status}); err != nil {
		return err
	}
	const text = "The deal had already ended, so the issue is closed. Nothing about the deal changes."
	return notifyDeal(ctx, tx, d.ID, dealNote{
		key: emailtpl.DealDisputeResolved, to: []string{"buyer", "seller"}, suffix: ":" + disputeID.String(),
		title: "The issue on {Listing} was closed", body: text,
		extra: map[string]string{"Outcome": text, "Note": note},
	})
}

// disputeOutcomeText tells the parties what an outcome means. listing is where
// a cancelled deal left the listing.
func disputeOutcomeText(outcome, listing string) string {
	switch outcome {
	case models.OutcomeResume:
		return "The deal is back on track."
	case models.OutcomeCancel:
		if listing != models.ListingPublished {
			return "The deal was cancelled."
		}
		return "The deal was cancelled and the listing is available again."
	default:
		return "The payment is with Escrow.com, so its dispute process decides the money. The deal stays paused until Escrow.com releases or refunds it."
	}
}
