package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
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
	defaultDDDays          = 21
	minDDDays              = 7
	maxDDDays              = 60
	minExclusivityDays     = 1
	maxExclusivityDays     = 60
	maxLOIAssets           = 8000
	maxLOIConditions       = 2000
	maxGoverningLaw        = 200
	exclusivityReminderCap = 20
)

// LOIInput is a full replacement of the draft letter of intent.
type LOIInput struct {
	AmountCents     int64  `json:"amountCents"`
	Assets          string `json:"assets"`
	DDDays          int    `json:"ddDays"`
	ExclusivityDays int    `json:"exclusivityDays"`
	TargetClose     string `json:"targetClose"`
	SupportDays     int    `json:"supportDays"`
	Conditions      string `json:"conditions"`
	GoverningLaw    string `json:"governingLaw"`
	// DocumentHash is the letter the editor opened. A save from an older copy
	// is refused instead of undoing the other side's change. Clients that
	// predate it leave it out.
	DocumentHash string `json:"documentHash"`
}

var errLetterChanged = apierr.New(http.StatusConflict, CodeDocumentChanged,
	"The other side changed this letter after you opened it. Read their changes, then make yours again.")

// EditLOI replaces the draft. Any change clears both signatures and is logged with a diff.
func (s *DealService) EditLOI(ctx context.Context, userID, dealID uuid.UUID, in LOIInput) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	draft, err := normalizeLOI(in)
	if err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if !d.UsesLOI || d.Status != models.DealLOI {
			return apierr.Conflict("The letter of intent can only be edited while it is a draft.")
		}
		if in.DocumentHash != "" && in.DocumentHash != loiHash(d) {
			return errLetterChanged
		}
		changes := loiDiff(d, draft)
		if len(changes) == 0 {
			return nil
		}
		if draft.AmountCents != d.AmountCents {
			// The note is signed and never changes, and upfront part plus note
			// has to equal the price, so an agreed note fixes the price.
			if n, ok, err := repos.GetSellerNote(ctx, tx, dealID); err != nil {
				return err
			} else if ok && n.Status == "accepted" {
				return apierr.Conflict("The seller note you agreed fixes the price at " + formatMoneyIn(d.AmountCents, d.Currency) +
					". You can still change the other terms. To agree a different price, walk away from this letter and start again with a new offer.")
			}
			// The seller may propose any price; the buyer is checked when they sign.
			if role == "buyer" {
				if err := requireIdentityForAmount(ctx, tx, userID, draft.AmountCents, d.Currency); err != nil {
					return err
				}
			}
		}
		if err := repos.SaveLOIDraft(ctx, tx, dealID, draft); err != nil {
			return err
		}
		return loiChanged(ctx, tx, dealID, userID, role, "letter of intent edited", changes)
	})
}

// loiChanged records that a draft's terms changed after its signatures were
// cleared, and asks the other side to read it again.
func loiChanged(ctx context.Context, tx pgx.Tx, dealID, userID uuid.UUID, role, reason string, changes []map[string]any) error {
	if err := repos.VoidDealSignatures(ctx, tx, dealID, models.AgreementLOI, reason); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventLOIEdited, map[string]any{"role": role, "changes": changes}); err != nil {
		return err
	}
	other := "seller"
	if role == "seller" {
		other = "buyer"
	}
	return notifyDeal(ctx, tx, dealID, dealNote{
		key: emailtpl.LOIUpdated, to: []string{other}, suffix: eventSuffix(),
		title: "The letter of intent for {Listing} was updated",
		body:  "Both signatures were cleared. Review the new draft.",
		byRole: map[string]map[string]string{
			other: {"Next": "Review the updated letter of intent and sign it again."},
		},
	})
}

// SignLOI records the caller's signature. When both have signed, the text is frozen,
// the deal moves to due diligence, and other offers are paused.
func (s *DealService) SignLOI(ctx context.Context, userID, dealID uuid.UUID, signing Signing) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	if err := signing.checkConsent(); err != nil {
		return models.Deal{}, err
	}
	name, err := signatureName(signing.SignedName)
	if err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if !d.UsesLOI || d.Status != models.DealLOI {
			return apierr.Conflict("The letter of intent can only be signed while it is a draft.")
		}
		if err := loiReadyToSign(d); err != nil {
			return err
		}
		if role == "buyer" {
			if err := requireIdentityForAmount(ctx, tx, userID, d.AmountCents, d.Currency); err != nil {
				return err
			}
		}
		ok, err := repos.SignLOI(ctx, tx, dealID, role == "buyer", name)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("You already signed this letter of intent.")
		}
		// d was read under the lock, before this signature. shownHash is what ties
		// it to the letter the signer was looking at.
		if err := recordSignature(ctx, tx, s.blockPlaceholders, userID, name, signing, signedDocument{
			subject: models.SignatureDealAgreement, dealID: &dealID, agreementKind: models.AgreementLOI, role: role,
			text: loiDocument(d), shownHash: loiHash(d),
		}); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventLOISigned, map[string]any{"role": role}); err != nil {
			return err
		}
		sigs, err := repos.ReadLOISignatures(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if sigs.BuyerAt == nil || sigs.SellerAt == nil {
			other := "seller"
			if role == "seller" {
				other = "buyer"
			}
			return notifyDeal(ctx, tx, dealID, dealNote{
				key: emailtpl.LOISignatureNeeded, to: []string{other}, suffix: eventSuffix(),
				title: "A letter of intent is waiting on {Listing}",
				body:  "The other side has signed. Review and sign yours.",
				byRole: map[string]map[string]string{
					other: {"Next": "Sign the letter of intent to start due diligence."},
				},
			})
		}
		d.LOIBuyerSignedAt, d.LOISellerSignedAt = sigs.BuyerAt, sigs.SellerAt
		d.LOIBuyerSignedName, d.LOISellerSignedName = sigs.BuyerName, sigs.SellerName
		body := loiDocument(d)
		signedAt := *sigs.BuyerAt
		if sigs.SellerAt.After(signedAt) {
			signedAt = *sigs.SellerAt
		}
		ddEnds := signedAt.Add(time.Duration(d.DDDays) * 24 * time.Hour)
		exclEnds := signedAt.Add(time.Duration(d.ExclusivityDays) * 24 * time.Hour)
		if err := repos.StartDueDiligence(ctx, tx, dealID, body, *sigs.BuyerAt, *sigs.SellerAt, sigs.BuyerName, sigs.SellerName, ddEnds, exclEnds); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, nil, models.EventLOIExecuted, map[string]any{
			"ddEndsAt": ddEnds, "exclusivityEndsAt": exclEnds,
		}); err != nil {
			return err
		}
		paused, err := repos.PauseOtherOffers(ctx, tx, d.ListingID)
		if err != nil {
			return err
		}
		for _, o := range paused {
			if err := notifyPausedOffer(ctx, tx, o, d.ListingID, dealID); err != nil {
				return err
			}
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.LOIExecuted, to: []string{"buyer", "seller"},
			title: "The letter of intent for {Listing} is signed",
			body:  "Due diligence and exclusivity have started.",
			byRole: map[string]map[string]string{
				"buyer":  {"Next": "Complete due diligence, then proceed to the purchase agreement or walk away."},
				"seller": {"Next": "The buyer is in due diligence. Exclusivity runs until it ends or you both extend it."},
			},
		})
	})
}

// WalkAway ends a deal that is still on a letter of intent or in due diligence.
func (s *DealService) WalkAway(ctx context.Context, userID, dealID uuid.UUID, reason string) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	reason = strings.TrimSpace(reason)
	if err := checkLen("Reason", reason, 1, 2000); err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if d.Status != models.DealLOI && d.Status != models.DealDueDiligence {
			return apierr.Conflict("This deal can no longer be ended from the letter of intent.")
		}
		return endLOIDeal(ctx, tx, d, &userID, role, reason)
	})
}

// endLOIDeal cancels the deal, puts the listing back, and resumes paused offers.
func endLOIDeal(ctx context.Context, tx pgx.Tx, d models.Deal, actorID *uuid.UUID, role, reason string) error {
	if err := repos.UpdateDeal(ctx, tx, d.ID, repos.DealUpdate{Status: models.DealCancelled}); err != nil {
		return err
	}
	if _, err := returnListing(ctx, tx, d); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, d.ID, actorID, models.EventDealWalkedAway, map[string]any{"role": role, "reason": reason}); err != nil {
		return err
	}
	return notifyDeal(ctx, tx, d.ID, dealNote{
		key: emailtpl.DealCancelled, to: []string{"buyer", "seller"}, suffix: eventSuffix(),
		title: "{Listing}: the deal was cancelled", body: "A party walked away from the letter of intent.",
	})
}

// Proceed asks the seller to move from due diligence to the purchase agreements.
func (s *DealService) Proceed(ctx context.Context, userID, dealID uuid.UUID) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if role != "buyer" {
			return apierr.Forbidden("Only the buyer can ask to proceed.")
		}
		if d.Status != models.DealDueDiligence {
			return apierr.Conflict("Proceed from due diligence, after the letter of intent is signed.")
		}
		if d.ProceedRequestedAt != nil {
			return apierr.Conflict("You've already asked to proceed. Waiting on the seller.")
		}
		ok, err := repos.RequestProceed(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("You've already asked to proceed. Waiting on the seller.")
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventProceedRequested, map[string]any{"role": role}); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.LOIProceedRequested, to: []string{"seller"}, suffix: eventSuffix(),
			title: "The buyer wants to proceed on {Listing}",
			body:  "Confirm to open the purchase agreements.",
			byRole: map[string]map[string]string{
				"seller": {"Next": "Confirm to carry the letter of intent into the purchase agreements."},
			},
		})
	})
}

// ConfirmProceed opens the binding agreements with the LOI's terms.
func (s *DealService) ConfirmProceed(ctx context.Context, userID, dealID uuid.UUID) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if role != "seller" {
			return apierr.Forbidden("Only the seller can confirm.")
		}
		if d.Status != models.DealDueDiligence || d.ProceedRequestedAt == nil {
			return apierr.Conflict("The buyer has not asked to proceed yet.")
		}
		if err := repos.ConfirmProceed(ctx, tx, dealID, d.LOISupportDays); err != nil {
			return err
		}
		// The binding agreements are rewritten from the letter's final terms.
		if err := writeAgreements(ctx, tx, dealID, false); err != nil {
			return err
		}
		if err := repos.DeclinePausedOffers(ctx, tx, d.ListingID); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventProceedConfirmed, map[string]any{
			"amountCents": d.AmountCents, "supportDays": d.LOISupportDays,
		}); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.LOIProceeded, to: []string{"buyer", "seller"},
			title: "Purchase agreements are ready for {Listing}",
			body:  "The letter of intent's terms were carried into the agreements.",
			byRole: map[string]map[string]string{
				"buyer":  {"Next": "Review and sign the purchase agreements so funding can start."},
				"seller": {"Next": "Review and sign the purchase agreements so funding can start."},
			},
		})
	})
}

// ExclusivityInput proposes a new exclusivity end date.
type ExclusivityInput struct {
	EndsOn string `json:"endsOn"`
	Signing
}

// ProposeExclusivity starts an amendment. Replacing an unsigned one resets its signatures.
func (s *DealService) ProposeExclusivity(ctx context.Context, userID, dealID uuid.UUID, in ExclusivityInput) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	if err := in.checkConsent(); err != nil {
		return models.Deal{}, err
	}
	name, err := signatureName(in.SignedName)
	if err != nil {
		return models.Deal{}, err
	}
	endsOn, err := parseCloseDate(in.EndsOn)
	if err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if d.Status != models.DealDueDiligence || d.ExclusivityEndsAt == nil {
			return apierr.Conflict("Exclusivity can be extended once the letter of intent is signed.")
		}
		// The new end is the end of that UTC day, at most 60 days from now, and after the current end
		// unless exclusivity has already lapsed.
		newEnd := endsOn.Add(24*time.Hour - time.Second)
		now := time.Now()
		if !newEnd.After(now) {
			return apierr.Validation("Pick an end date after today.")
		}
		if newEnd.After(now.Add(time.Duration(maxExclusivityDays) * 24 * time.Hour)) {
			return apierr.Validation("Exclusivity can run at most 60 days from today.")
		}
		if newEnd.Before(*d.ExclusivityEndsAt) && d.ExclusivityEndsAt.After(now) {
			return apierr.Validation("The new end date has to be later than the current exclusivity.")
		}
		nowStamp := now
		a := models.LOIAmendment{
			ExclusivityEndsAt: newEnd, ProposedBy: role, Body: "pending",
		}
		if role == "buyer" {
			a.BuyerSignedAt, a.BuyerSignedName = &nowStamp, name
		} else {
			a.SellerSignedAt, a.SellerSignedName = &nowStamp, name
		}
		a.Body = AmendmentText(d.ProductName, d.Reference, d.Buyer.DisplayName, d.Seller.DisplayName,
			FormatLOIDate(newEnd), name, "")
		amendmentID, err := repos.ReplaceAmendment(ctx, tx, dealID, a)
		if err != nil {
			return err
		}
		if err := recordSignature(ctx, tx, s.blockPlaceholders, userID, name, in.Signing, signedDocument{
			subject: models.SignatureLOIAmendment, dealID: &dealID, amendmentID: &amendmentID, role: role, text: a.Body,
			termsFixed: true, // the proposer's own terms, from this request
		}); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventExclusivityProposed, map[string]any{
			"role": role, "exclusivityEndsAt": newEnd,
		}); err != nil {
			return err
		}
		other := "seller"
		if role == "seller" {
			other = "buyer"
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.ExclusivityProposed, to: []string{other}, suffix: eventSuffix(),
			title: "Exclusivity on {Listing} can be extended",
			body:  "Sign the amendment if you agree.",
			extra: map[string]string{"Date": FormatLOIDate(newEnd)},
			byRole: map[string]map[string]string{
				other: {"Next": "Sign the amendment to extend exclusivity."},
			},
		})
	})
}

// SignExclusivity is the other party's signature. Both signatures apply the new end date.
func (s *DealService) SignExclusivity(ctx context.Context, userID, dealID uuid.UUID, signing Signing) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	if err := signing.checkConsent(); err != nil {
		return models.Deal{}, err
	}
	name, err := signatureName(signing.SignedName)
	if err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if d.Status != models.DealDueDiligence {
			return apierr.Conflict("Exclusivity can be extended once the letter of intent is signed.")
		}
		open, err := repos.OpenAmendment(ctx, tx, dealID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("There is no exclusivity amendment to sign.")
		}
		if err != nil {
			return err
		}
		if open.ProposedBy == role {
			return apierr.Conflict("You're waiting on the other party to sign this amendment.")
		}
		if !open.ExclusivityEndsAt.After(time.Now()) {
			return apierr.Conflict("The end date in this amendment has passed. Propose a new one.")
		}
		ok, err := repos.SignAmendment(ctx, tx, dealID, role == "buyer", name)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("You already signed this amendment.")
		}
		if err := recordSignature(ctx, tx, s.blockPlaceholders, userID, name, signing, signedDocument{
			subject: models.SignatureLOIAmendment, dealID: &dealID, amendmentID: &open.ID, role: role, text: open.Body,
		}); err != nil {
			return err
		}
		proposer := open.SellerSignedName
		if open.ProposedBy == "buyer" {
			proposer = open.BuyerSignedName
		}
		body := AmendmentText(d.ProductName, d.Reference, d.Buyer.DisplayName, d.Seller.DisplayName,
			FormatLOIDate(open.ExclusivityEndsAt), proposer, name)
		if err := repos.ApplyAmendment(ctx, tx, dealID, body, open.ExclusivityEndsAt); err != nil {
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventExclusivityExtended, map[string]any{
			"role": role, "exclusivityEndsAt": open.ExclusivityEndsAt,
		}); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.ExclusivityExtended, to: []string{"buyer", "seller"}, suffix: eventSuffix(),
			title: "Exclusivity on {Listing} was extended",
			body:  "Both parties signed the amendment.",
			extra: map[string]string{"Date": FormatLOIDate(open.ExclusivityEndsAt)},
		})
	})
}

// RemindExclusivity tells both parties three days before exclusivity ends, and again when it ends.
func (s *DealService) RemindExclusivity(ctx context.Context) (int, error) {
	total := 0
	for {
		var n int
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			rows, err := repos.ClaimExclusivityReminders(ctx, tx, exclusivityReminderCap)
			if err != nil {
				return err
			}
			n = len(rows)
			for _, r := range rows {
				key := emailtpl.ExclusivityEnding
				title := "Exclusivity on {Listing} ends soon"
				body := "Proceed to the purchase agreement, or exclusivity ends."
				when := "3d"
				if r.Due {
					key = emailtpl.ExclusivityEnded
					title = "Exclusivity on {Listing} has ended"
					body = "The seller may relist without the buyer's consent."
					when = "due"
				}
				if err := notifyDeal(ctx, tx, r.DealID, dealNote{
					key: key, to: []string{"buyer", "seller"},
					suffix: ":" + r.EndsAt.UTC().Format(time.RFC3339),
					title:  title, body: body,
					extra: map[string]string{"Date": FormatLOIDate(r.EndsAt)},
				}); err != nil {
					return err
				}
				if err := repos.AddDealEvent(ctx, tx, r.DealID, nil, models.EventExclusivityReminder, map[string]any{"when": when}); err != nil {
					return err
				}
				if err := repos.MarkExclusivityReminded(ctx, tx, r.DealID, r.Due); err != nil {
					return err
				}
			}
			return nil
		})
		total += n
		if err != nil || n < exclusivityReminderCap {
			return total, err
		}
	}
}

// RunExclusivityReminders sends the T−3 and T reminders until ctx is cancelled.
func (s *DealService) RunExclusivityReminders(ctx context.Context, logger *slog.Logger, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("exclusivity_reminders", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "exclusivity reminders", func() {
				if n, err := s.RemindExclusivity(ctx); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					logger.ErrorContext(ctx, "exclusivity reminders", "err", err)
				} else if n > 0 {
					logger.InfoContext(ctx, "exclusivity reminders", "count", n)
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

func normalizeLOI(in LOIInput) (repos.LOIDraft, error) {
	var d repos.LOIDraft
	if err := checkPrice(in.AmountCents); err != nil {
		return d, err
	}
	if in.DDDays < minDDDays || in.DDDays > maxDDDays {
		return d, apierr.Validation("Due diligence must be 7 to 60 days.")
	}
	if in.ExclusivityDays < minExclusivityDays || in.ExclusivityDays > maxExclusivityDays {
		return d, apierr.Validation("Exclusivity must be 1 to 60 days.")
	}
	if in.SupportDays < 0 || in.SupportDays > 365 {
		return d, apierr.Validation("Support window must be 0 to 365 days.")
	}
	assets := strings.TrimSpace(in.Assets)
	if err := checkLen("Assets included", assets, 0, maxLOIAssets); err != nil {
		return d, err
	}
	conditions := strings.TrimSpace(in.Conditions)
	if err := checkLen("Conditions", conditions, 0, maxLOIConditions); err != nil {
		return d, err
	}
	law := strings.TrimSpace(in.GoverningLaw)
	if err := checkLen("Governing law", law, 0, maxGoverningLaw); err != nil {
		return d, err
	}
	closeOn, err := parseCloseDate(in.TargetClose)
	if err != nil {
		return d, err
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if closeOn.Before(today) {
		return d, apierr.Validation("The target close date has to be today or later.")
	}
	if closeOn.After(today.AddDate(2, 0, 0)) {
		return d, apierr.Validation("The target close date has to be within two years.")
	}
	d = repos.LOIDraft{
		AmountCents: in.AmountCents, Assets: assets, DDDays: in.DDDays, ExclusivityDays: in.ExclusivityDays,
		TargetClose: closeOn, SupportDays: in.SupportDays, Conditions: conditions, GoverningLaw: law,
	}
	return d, nil
}

func parseCloseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, apierr.Validation("Enter the target close date as YYYY-MM-DD.")
	}
	return t, nil
}

func loiReadyToSign(d models.Deal) error {
	if strings.TrimSpace(d.GoverningLaw) == "" {
		return apierr.Validation("Add the governing law before signing.")
	}
	if d.TargetClose == nil {
		return apierr.Validation("Add a target close date before signing.")
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if d.TargetClose.Before(today) {
		return apierr.Validation("The target close date has to be today or later.")
	}
	return nil
}

func loiDiff(d models.Deal, next repos.LOIDraft) []map[string]any {
	var out []map[string]any
	add := func(field string, from, to any) {
		if from != to {
			out = append(out, map[string]any{"field": field, "from": from, "to": to})
		}
	}
	add("price", d.AmountCents, next.AmountCents)
	add("assets", d.LOIAssets, next.Assets)
	add("dueDiligenceDays", d.DDDays, next.DDDays)
	add("exclusivityDays", d.ExclusivityDays, next.ExclusivityDays)
	add("targetClose", dateOnly(d.TargetClose), next.TargetClose.Format("2006-01-02"))
	add("supportDays", d.LOISupportDays, next.SupportDays)
	add("conditions", d.LOIConditions, next.Conditions)
	add("governingLaw", d.GoverningLaw, next.GoverningLaw)
	return out
}

func dateOnly(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func loiDocument(d models.Deal) string {
	return LOIText(loiTerms(d))
}

// loiHash identifies a draft's terms (Signing.DocumentHash). It leaves out the
// signature lines, so the other side signing doesn't make the draft "changed".
func loiHash(d models.Deal) string {
	t := loiTerms(d)
	t.BuyerSignedName, t.SellerSignedName, t.BuyerSignedOn, t.SellerSignedOn = "", "", "", ""
	return documentHash(LOIText(t))
}

// loiPayment describes how the price is paid. With a seller note only the
// upfront part is cash at close; the rest is paid under the note's own terms.
func loiPayment(d models.Deal) string {
	if d.UpfrontCents == nil || *d.UpfrontCents >= d.AmountCents {
		return "Cash at close"
	}
	return formatMoneyIn(*d.UpfrontCents, d.Currency) + " in cash at close, and the remaining " +
		formatMoneyIn(d.AmountCents-*d.UpfrontCents, d.Currency) +
		" under a seller note on the terms set out in the seller note agreement"
}

func loiTerms(d models.Deal) LOITerms {
	return LOITerms{
		AssetType: d.AssetType,
		BuyerName: d.Buyer.DisplayName, SellerName: d.Seller.DisplayName, ProductName: d.ProductName, Reference: d.Reference,
		Amount: formatMoneyIn(d.AmountCents, d.Currency), Payment: loiPayment(d), Assets: d.LOIAssets,
		DDDays: d.DDDays, ExclusivityDays: d.ExclusivityDays, TargetClose: signedOn(d.TargetClose),
		SupportDays: d.LOISupportDays, Conditions: d.LOIConditions, GoverningLaw: d.GoverningLaw,
		FeeWaived:       d.FeeBps == 0,
		BuyerSignedName: d.LOIBuyerSignedName, SellerSignedName: d.LOISellerSignedName,
		BuyerSignedOn: signedOn(d.LOIBuyerSignedAt), SellerSignedOn: signedOn(d.LOISellerSignedAt),
	}
}

func signedOn(t *time.Time) string {
	if t == nil {
		return ""
	}
	return FormatLOIDate(*t)
}

// fillLOI attaches the draft or the frozen text, and any open amendment.
func fillLOI(ctx context.Context, db repos.DBTX, d *models.Deal) error {
	if !d.UsesLOI {
		return nil
	}
	frozen := ""
	for _, a := range d.Agreements {
		if a.Kind == models.AgreementLOI && a.Body != "" {
			frozen = a.Body
			break
		}
	}
	text := frozen
	if text == "" {
		text = loiDocument(*d)
	}
	d.LOI = &models.LOI{
		AmountCents: d.AmountCents, PaymentStructure: models.PaymentCashAtClose, Assets: d.LOIAssets,
		DDDays: d.DDDays, ExclusivityDays: d.ExclusivityDays, TargetClose: dateOnly(d.TargetClose),
		SupportDays: d.LOISupportDays, Conditions: d.LOIConditions, GoverningLaw: d.GoverningLaw,
		BuyerSignedAt: d.LOIBuyerSignedAt, SellerSignedAt: d.LOISellerSignedAt,
		BuyerSignedName: d.LOIBuyerSignedName, SellerSignedName: d.LOISellerSignedName,
		Text: text, TextVersion: LOITextVersion, DocumentHash: loiHash(*d),
	}
	a, err := repos.OpenAmendment(ctx, db, d.ID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	a.DocumentHash = documentHash(a.Body)
	d.OpenAmendment = &a
	return nil
}

func notifyPausedOffer(ctx context.Context, tx repos.DBTX, o repos.PausedOffer, listingID, dealID uuid.UUID) error {
	name, err := shownName(ctx, tx, listingID, o.BuyerID)
	if err != nil {
		return err
	}
	return enqueue(ctx, tx, notice{
		userID: o.BuyerID, key: emailtpl.OfferPaused, dedupe: o.ID.String() + ":" + dealID.String(),
		path: listingPath(listingID), title: "The seller is in exclusive talks",
		body: "Your offer is paused until those talks end.",
		data: map[string]string{"Listing": name, "Amount": moneyIn(o.AmountCents, o.Currency).String()},
	})
}

// usesLOI reports whether accepting this price on this listing opens a letter
// of intent: the listing asks for one, or the price is worth the platform's
// threshold, which is in US dollars. With no exchange rate it opens one.
func (t dealTerms) usesLOI(listing repos.ListingForOffer, amountCents int64) bool {
	// A share sale always starts on a letter of intent (openDeal).
	if listing.UseLOI || saleTypeWithoutOffer(listing.SaleTypes) == models.SaleShare {
		return true
	}
	usd, ok := t.rates.USDCents(amountCents, listing.Currency)
	return !ok || usd >= t.loiThresholdCents
}
