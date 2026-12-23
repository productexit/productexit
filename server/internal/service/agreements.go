package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// writeAgreements stores the text of a deal's agreements from its current
// terms. An agreement either party has signed is never changed. With onlyEmpty,
// text that already exists is kept too.
func writeAgreements(ctx context.Context, tx repos.DBTX, dealID uuid.UUID, onlyEmpty bool) error {
	d, err := repos.GetDeal(ctx, tx, dealID)
	if err != nil {
		return err
	}
	current, err := repos.Agreements(ctx, tx, dealID)
	if err != nil {
		return err
	}
	terms, err := agreementTerms(ctx, tx, d)
	if err != nil {
		return err
	}
	buyerEmail, sellerEmail, err := repos.DealPartyEmails(ctx, tx, dealID)
	if err != nil {
		return err
	}
	// The blanks the parties filled in (L-3), substituted into unsigned text only.
	fields, err := repos.AgreementFieldValues(ctx, tx, dealID)
	if err != nil {
		return err
	}
	for _, a := range current {
		if a.Kind == models.AgreementLOI || a.BuyerSignedAt != nil || a.SellerSignedAt != nil || (onlyEmpty && a.Body != "") {
			continue
		}
		body := AgreementText(a.Kind, terms)
		if body == "" {
			return fmt.Errorf("no agreement template for %q", a.Kind)
		}
		body = applyAgreementFields(body, fields)
		// Neither party may see the other's email, even if one typed it into a
		// name, a product name or the list of assets.
		body = withoutEmails(body, buyerEmail, sellerEmail)
		if err := repos.SetAgreementBody(ctx, tx, dealID, a.Kind, body); err != nil {
			return err
		}
	}
	return nil
}

func withoutEmails(text string, emails ...string) string {
	for _, e := range emails {
		if e != "" {
			text = regexp.MustCompile("(?i)"+regexp.QuoteMeta(e)).ReplaceAllLiteralString(text, "[email address removed]")
		}
	}
	return text
}

// agreementTerms gathers what the agreement templates say about a deal.
func agreementTerms(ctx context.Context, db repos.DBTX, d models.Deal) (AgreementTerms, error) {
	t := AgreementTerms{
		AssetType: d.AssetType,
		BuyerName: d.Buyer.DisplayName, SellerName: d.Seller.DisplayName, ProductName: d.ProductName,
		Reference: d.Reference, Price: formatMoneyIn(d.AmountCents, d.Currency),
		InspectionDays: d.InspectionDays, SupportDays: d.SupportDays, NonCompeteMonths: d.NonCompeteMonths,
		Assets: d.LOIAssets, FeeWaived: d.FeeBps == 0,
	}
	// The letter's own terms count only once both parties have signed it.
	if d.UsesLOI && d.LOIBuyerSignedAt != nil && d.LOISellerSignedAt != nil {
		t.FromLOI, t.Conditions, t.GoverningLaw = true, d.LOIConditions, d.GoverningLaw
		t.TargetClose = signedOn(d.TargetClose)
	}
	items, err := repos.HandoverItems(ctx, db, d.ID)
	if err != nil {
		return t, err
	}
	for _, it := range items {
		t.HandoverItems = append(t.HandoverItems, it.Title)
	}
	if d.SaleType == models.SaleShare {
		jurisdiction, _, ok, err := repos.GetDisclosure(ctx, db, d.ID)
		if err != nil {
			return t, err
		}
		if ok {
			t.Jurisdiction = jurisdiction
		}
	}
	n, ok, err := repos.GetSellerNote(ctx, db, d.ID)
	if err != nil {
		return t, err
	}
	if ok && n.Status == "accepted" {
		t.SellerNote = fmt.Sprintf("%s of the price is deferred under the seller note accepted in the deal room: interest %d.%02d%% a year, %s payments over %s. The note must be countersigned by the Buyer before escrow is funded, and its schedule forms part of this agreement.",
			formatMoneyIn(n.PrincipalCents, d.Currency), n.RateBps/100, n.RateBps%100, n.Frequency, plural(n.TermMonths, "month"))
	}
	e, ok, err := repos.GetEarnout(ctx, db, d.ID)
	if err != nil {
		return t, err
	}
	if ok && e.Status == "accepted" {
		var what string
		switch {
		case e.PercentBps != nil:
			what = fmt.Sprintf("a revenue share of %d.%02d%%", *e.PercentBps/100, *e.PercentBps%100)
		case e.TargetMRRCents != nil && e.AmountCents != nil:
			what = fmt.Sprintf("a payment of %s tied to monthly recurring revenue reaching %s",
				formatMoneyIn(*e.AmountCents, d.Currency), formatMoneyIn(*e.TargetMRRCents, d.Currency))
		}
		if what != "" {
			t.Earnout = fmt.Sprintf("Earnout: %s, measured every %s over %s, as accepted in the deal room.",
				what, plural(e.IntervalMonths, "month"), plural(e.Months, "month"))
		}
	}
	return t, nil
}

// repairableStatuses are the stages where no money has moved, so a deal opened
// before every agreement had text can still be put right.
var repairableStatuses = []string{
	models.DealLOI, models.DealDueDiligence, models.DealAwaitingSignatures, models.DealAwaitingFunding,
}

// voidedSignature records a signature that was made on an agreement with no text.
type voidedSignature struct {
	Agreement string    `json:"agreement"`
	Role      string    `json:"role"`
	Name      string    `json:"name"`
	SignedAt  time.Time `json:"signedAt"`
}

// repairAgreements writes the missing text of a deal that opened before every
// agreement had some. Text is never attached to an existing signature: a
// signature on an empty agreement is removed (and kept in the deal's event
// log), both parties are told, and a deal waiting for funding goes back to
// signatures. Deals with a live escrow transaction, and later stages, are left
// exactly as they are.
func (s *DealService) repairAgreements(ctx context.Context, dealID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !slices.Contains(repairableStatuses, d.Status) {
			return nil
		}
		if d.Status == models.DealAwaitingFunding {
			_, err := repos.LiveEscrow(ctx, tx, dealID)
			if err == nil {
				return nil
			}
			if !errors.Is(err, repos.ErrNotFound) {
				return err
			}
		}
		agreements, err := repos.Agreements(ctx, tx, dealID)
		if err != nil {
			return err
		}
		empty := false
		var voided []voidedSignature
		for _, a := range agreements {
			if a.Kind == models.AgreementLOI || a.Body != "" {
				continue
			}
			empty = true
			if a.BuyerSignedAt != nil {
				voided = append(voided, voidedSignature{a.Kind, "buyer", a.BuyerSignedName, *a.BuyerSignedAt})
			}
			if a.SellerSignedAt != nil {
				voided = append(voided, voidedSignature{a.Kind, "seller", a.SellerSignedName, *a.SellerSignedAt})
			}
		}
		if !empty {
			return nil
		}
		if len(voided) > 0 {
			if err := repos.VoidEmptyAgreementSignatures(ctx, tx, dealID); err != nil {
				return err
			}
			for _, v := range voided {
				if err := repos.VoidDealSignatures(ctx, tx, dealID, v.Agreement, "signed before the agreement had text"); err != nil {
					return err
				}
			}
		}
		if err := writeAgreements(ctx, tx, dealID, true); err != nil {
			return err
		}
		if len(voided) == 0 {
			return nil
		}
		if d.Status == models.DealAwaitingFunding {
			if err := repos.ReopenSignatures(ctx, tx, dealID); err != nil {
				return err
			}
		}
		data := map[string]any{"voided": voided}
		if err := repos.AddDealEvent(ctx, tx, dealID, nil, models.EventAgreementsReissued, data); err != nil {
			return err
		}
		if err := repos.AddSystemAudit(ctx, tx, "deal.empty_signatures_voided", "deal", dealID, data); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealAgreementsReissued, to: []string{"buyer", "seller"},
			title: "Sign your agreements again for {Listing}",
			body:  "Some signatures were made before the agreement had any text, so they were removed.",
		})
	})
}
