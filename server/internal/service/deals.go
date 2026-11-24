package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/escrowcom"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/repos"
)

const dealActivityLimit = 50

var (
	errDealNotFound = apierr.NotFound("Deal not found.")
	errItemNotFound = apierr.NotFound("Handover item not found.")
	errDealPaused   = apierr.Conflict("This deal is paused while an issue is open.")
)

// DealService runs the deal room. Every transition happens here, inside a
// transaction holding a row lock on the deal, and is written to deal_events.
type DealService struct {
	pool *pgxpool.Pool
	// escrow reports whether Escrow.com funding is configured and the site
	// that transaction links point to. NewEscrowService sets it.
	escrow func() (available bool, webBase string)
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
	d.ViewerRole = role
	d.FeeCents = feeCents(d.AmountCents, d.FeeBps)
	if d.FundedAt != nil && d.Status != models.DealCompleted && d.Status != models.DealRefunded {
		d.EscrowHeldCents = d.AmountCents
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
	if d.Activity, err = repos.DealActivity(ctx, s.pool, dealID, dealActivityLimit); err != nil {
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
// signed by both parties the deal moves to awaiting funding. The non-compete
// and post-sale support contract requires the name they type.
func (s *DealService) SignAgreement(ctx context.Context, userID, dealID uuid.UUID, kind, signedName string) (models.Deal, error) {
	if !models.Valid(kind, models.AgreementKinds) {
		return models.Deal{}, apierr.NotFound("Agreement not found.")
	}
	if kind == models.AgreementNonCompeteSupport {
		var err error
		signedName, err = signatureName(signedName)
		if err != nil {
			return models.Deal{}, err
		}
	} else {
		signedName = ""
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if d.Status != models.DealAwaitingSignatures {
			return apierr.Conflict("Agreements can only be signed before funding.")
		}
		signed, err := repos.SignAgreement(ctx, tx, dealID, kind, role == "buyer", signedName)
		if err != nil {
			return err
		}
		if !signed {
			return apierr.Conflict("You already signed this agreement.")
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventAgreementSigned,
			map[string]any{"agreement": kind, "role": role}); err != nil {
			return err
		}
		done, err := repos.AllAgreementsSigned(ctx, tx, dealID)
		if err != nil || !done {
			return err
		}
		now := time.Now()
		if err := repos.UpdateDeal(ctx, tx, dealID, repos.DealUpdate{
			Status: models.DealAwaitingFunding, AgreementsSignedAt: &now}); err != nil {
			return err
		}
		return repos.AddDealEvent(ctx, tx, dealID, nil, models.EventAgreementsComplete, nil)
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
		if err := repos.SetItemSent(ctx, tx, itemID, true, note); err != nil {
			return err
		}
		return repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventItemSent, map[string]any{"title": it.Title})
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
		if err := repos.SetItemConfirmed(ctx, tx, itemID, true); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventItemConfirmed, map[string]any{"title": it.Title}); err != nil {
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
		return repos.AddDealEvent(ctx, tx, dealID, nil, models.EventInspectionStarted,
			map[string]any{"endsAt": ends, "days": d.InspectionDays})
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
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, _ models.Deal, _ string) error {
		return repos.AddMessage(ctx, tx, dealID, userID, body)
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
		return repos.AddAudit(ctx, tx, userID, "deal.disputed", "deal", dealID, map[string]any{"from": prev})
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
