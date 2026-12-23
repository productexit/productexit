package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/saasmetrics"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// Deal statuses in which the shape of the deal can still be agreed.
var shapeOpenStatuses = map[string]bool{
	models.DealAwaitingSignatures: true, models.DealLOI: true,
	models.DealDueDiligence: true, models.DealAwaitingFunding: true,
}

// Statuses after close, where the business is running and support is logged.
var postCloseStatuses = map[string]bool{models.DealCompleted: true}

// DealStructuresService holds the shape of a deal beyond the price: sale type
// and disclosure (28.1), seller note (28.2), earnout (28.3), and the transition
// plan and support tracker (28.4).
type DealStructuresService struct {
	pool     *pgxpool.Pool
	auth     *AuthService
	now      func() time.Time
	dataRoom *DataRoomService
	billing  *BillingService
	// blockPlaceholders refuses signatures on documents with template blanks.
	blockPlaceholders bool
}

// WithBilling lets fees on seller notes be invoiced through Stripe. Invoicing
// is still off until platform_settings.seller_note_fee_billing is on.
func (s *DealStructuresService) WithBilling(b *BillingService) *DealStructuresService {
	s.billing = b
	return s
}

// NewDealStructuresService creates the service.
func NewDealStructuresService(pool *pgxpool.Pool, authSvc *AuthService) *DealStructuresService {
	return &DealStructuresService{pool: pool, auth: authSvc, now: time.Now}
}

// dealRole returns the caller's role and the deal, or a 404 to a non-party.
func (s *DealStructuresService) dealRole(ctx context.Context, db repos.DBTX, dealID, userID uuid.UUID) (models.Deal, string, error) {
	d, err := repos.GetDeal(ctx, db, dealID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.Deal{}, "", errDealNotFound
	}
	if err != nil {
		return models.Deal{}, "", err
	}
	role, ok := partyRole(d, userID)
	if !ok {
		return models.Deal{}, "", errDealNotFound
	}
	return d, role, nil
}

// lockDealRole is dealRole holding the deal's row lock until tx ends. Anything
// that agrees a part of the deal takes it first, like EscrowService.Start and
// EditLOI, so the price, the status and the escrow can't change underneath.
func (s *DealStructuresService) lockDealRole(ctx context.Context, tx pgx.Tx, dealID, userID uuid.UUID) (models.Deal, string, error) {
	d, err := repos.LockDeal(ctx, tx, dealID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.Deal{}, "", errDealNotFound
	}
	if err != nil {
		return models.Deal{}, "", err
	}
	role, ok := partyRole(d, userID)
	if !ok {
		return models.Deal{}, "", errDealNotFound
	}
	return d, role, nil
}

// noteStillOpen refuses a step of the seller note that can no longer change
// what goes through escrow: once Escrow.com has a transaction, its amount is
// fixed. A transaction cancelled before payment doesn't count. Call it with
// the deal locked.
func noteStillOpen(ctx context.Context, tx pgx.Tx, d models.Deal, tooLate string) error {
	if !shapeOpenStatuses[d.Status] {
		return apierr.Conflict(tooLate)
	}
	_, err := repos.LiveEscrow(ctx, tx, d.ID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return apierr.Conflict("An Escrow.com transaction is already open for this deal, so the seller note can't change. " +
		"If it is cancelled on Escrow.com before payment, you can agree a note and open escrow again.")
}

// ---- 28.1 sale types and disclosure ------------------------------------------

// SetSaleTypes is the seller choosing which sale types the listing accepts.
func (s *DealStructuresService) SetSaleTypes(ctx context.Context, ownerID, productID uuid.UUID, types []string) error {
	if len(types) == 0 {
		return apierr.Validation("Accept at least one sale type: asset, share or both.")
	}
	seen := map[string]bool{}
	clean := make([]string, 0, 2)
	for _, t := range types {
		t = strings.TrimSpace(t)
		if t != models.SaleAsset && t != models.SaleShare {
			return apierr.Validation("Sale types are asset or share.")
		}
		if !seen[t] {
			seen[t] = true
			clean = append(clean, t)
		}
	}
	sort.Strings(clean)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		listing, err := repos.CurrentListing(ctx, tx, productID, true)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Conflict("Create a listing before choosing the sale types.")
		}
		if err != nil {
			return err
		}
		if models.Valid(models.SaleShare, clean) {
			row, err := repos.LockListing(ctx, tx, listing.ID)
			if err != nil {
				return err
			}
			if isChannel(row.AssetType) {
				return apierr.Conflict("A channel can only be sold as an asset. To sell the company that owns it, list a company instead.")
			}
		}
		if err := repos.SetSaleTypes(ctx, tx, listing.ID, clean); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "listing.sale_types_set", "listing", listing.ID, map[string]any{"saleTypes": clean})
	})
}

// SaveDisclosure is the seller's jurisdiction and "no undisclosed liabilities"
// statement for a share sale. It goes to the buyer's deal room.
func (s *DealStructuresService) SaveDisclosure(ctx context.Context, sellerID, dealID uuid.UUID, jurisdiction string, confirmed bool) error {
	jurisdiction = strings.TrimSpace(jurisdiction)
	if n := len([]rune(jurisdiction)); n < 2 || n > 80 {
		return apierr.Validation("Name the jurisdiction the company is registered in.")
	}
	if err := requireCleanText(jurisdiction); err != nil {
		return err
	}
	if !confirmed {
		return apierr.Validation("Confirm that the company has no undisclosed liabilities.")
	}
	var legalFor repos.DealLegalContext
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDealNotFound
		}
		if err != nil {
			return err
		}
		if role, ok := partyRole(d, sellerID); !ok || role != "seller" {
			return errDealNotFound
		}
		if d.SaleType != models.SaleShare {
			return apierr.Conflict("A disclosure is only needed for a share sale.")
		}
		if !shapeOpenStatuses[d.Status] {
			return apierr.Conflict("The disclosure can't change at this stage of the deal.")
		}
		if err := repos.UpsertDisclosure(ctx, tx, dealID, sellerID, jurisdiction); err != nil {
			return err
		}
		if legalFor, err = repos.DealLegalFor(ctx, tx, dealID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, sellerID, "deal.disclosure_saved", "deal", dealID, map[string]any{})
	})
	if err != nil {
		return err
	}
	// The disclosure is also filed in the Legal folder, so the buyer's data room has it.
	s.fileLegal(ctx, legalFor, "share-disclosure-"+legalFor.Reference+".txt",
		disclosureDocument(legalFor, jurisdiction, s.now().UTC()))
	return nil
}

// ---- 28.2 seller note ---------------------------------------------------------

// SellerNoteInput is the buyer's proposal.
type SellerNoteInput struct {
	PrincipalCents int64  `json:"principalCents"`
	RateBps        int    `json:"rateBps"`
	TermMonths     int    `json:"termMonths"`
	Frequency      string `json:"frequency"`
}

// ProposeSellerNote is the buyer offering to pay part of the price over time.
func (s *DealStructuresService) ProposeSellerNote(ctx context.Context, buyerID, dealID uuid.UUID, in SellerNoteInput) error {
	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.lockDealRole(ctx, tx, dealID, buyerID)
		if err != nil {
			return err
		}
		if role != "buyer" {
			return errDealNotFound
		}
		if err := noteStillOpen(ctx, tx, d, "A seller note can only be proposed before the deal is funded."); err != nil {
			return err
		}
		if err := validateSellerNote(in, d.AmountCents); err != nil {
			return err
		}
		ok, err := repos.ProposeSellerNote(ctx, tx, dealID, buyerID, repos.SellerNoteRow{
			PrincipalCents: in.PrincipalCents, RateBps: in.RateBps, TermMonths: in.TermMonths, Frequency: in.Frequency,
		})
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("This deal's seller note is already agreed.")
		}
		return repos.AddAudit(ctx, tx, buyerID, "deal.seller_note_proposed", "deal", dealID,
			map[string]any{"principalCents": in.PrincipalCents, "rateBps": in.RateBps, "termMonths": in.TermMonths})
	})
}

func validateSellerNote(in SellerNoteInput, priceCents int64) error {
	if in.PrincipalCents <= 0 || in.PrincipalCents >= priceCents {
		return apierr.Validation("The seller note must be more than $0 and less than the price.")
	}
	if in.RateBps < 0 || in.RateBps > 3000 {
		return apierr.Validation("The interest rate must be between 0% and 30% a year.")
	}
	if in.TermMonths < 1 || in.TermMonths > 120 {
		return apierr.Validation("The term must be between 1 and 120 months.")
	}
	switch in.Frequency {
	case "monthly":
	case "quarterly":
		if in.TermMonths%3 != 0 {
			return apierr.Validation("A quarterly note needs a term in whole quarters.")
		}
	default:
		return apierr.Validation("Payments are monthly or quarterly.")
	}
	return nil
}

// AcceptSellerNote is the seller agreeing. The schedule is made, and the
// upfront part becomes the amount paid through escrow.
func (s *DealStructuresService) AcceptSellerNote(ctx context.Context, sellerID, dealID uuid.UUID, signing Signing) error {
	if err := requireVerifiedEmail(ctx, s.pool, sellerID); err != nil {
		return err
	}
	if err := signing.checkConsent(); err != nil {
		return err
	}
	name, err := signatureName(signing.SignedName)
	if err != nil {
		return err
	}
	var document []byte
	var legalFor repos.DealLegalContext
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.lockDealRole(ctx, tx, dealID, sellerID)
		if err != nil {
			return err
		}
		if role != "seller" {
			return errDealNotFound
		}
		if err := noteStillOpen(ctx, tx, d, "The seller note can only be agreed before the deal is funded."); err != nil {
			return err
		}
		n, ok, err := repos.GetSellerNote(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !ok || n.Status != "proposed" {
			return apierr.Conflict("There is no seller note waiting for your answer.")
		}
		if err := validateSellerNote(SellerNoteInput{PrincipalCents: n.PrincipalCents, RateBps: n.RateBps,
			TermMonths: n.TermMonths, Frequency: n.Frequency}, d.AmountCents); err != nil {
			return err
		}
		c, err := repos.DealLegalFor(ctx, tx, dealID)
		if err != nil {
			return err
		}
		shown, err := noteHash(c, n, nil)
		if err != nil {
			return err
		}
		start := s.now().UTC()
		rows, err := amortize(n.PrincipalCents, n.RateBps, n.TermMonths, n.Frequency, start)
		if err != nil {
			return err
		}
		for i := range rows {
			rows[i].DealID = dealID
		}
		if err := repos.InsertInstallments(ctx, tx, dealID, rows); err != nil {
			return err
		}
		if ok, err := repos.AcceptSellerNote(ctx, tx, dealID, sellerID, name); err != nil {
			return err
		} else if !ok {
			return apierr.Conflict("The seller note changed while you were reading it. Review it again.")
		}
		if err := repos.SetUpfront(ctx, tx, dealID, d.AmountCents-n.PrincipalCents); err != nil {
			return err
		}
		if err := repos.RecordFeeReceivable(ctx, tx, dealID, sellerID, feeCents(d.AmountCents, d.FeeBps)-feeCents(d.AmountCents-n.PrincipalCents, d.FeeBps), d.Currency); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, sellerID, "deal.seller_note_accepted", "deal", dealID,
			map[string]any{"principalCents": n.PrincipalCents, "installments": len(rows)}); err != nil {
			return err
		}
		// A draft letter of intent says how the price is paid, so a signature
		// already on it is on terms that have just changed.
		if d.Status == models.DealLOI && (d.LOIBuyerSignedAt != nil || d.LOISellerSignedAt != nil) {
			if err := repos.ClearLOISignatures(ctx, tx, dealID); err != nil {
				return err
			}
			if err := loiChanged(ctx, tx, dealID, sellerID, role, "seller note agreed", []map[string]any{
				{"field": "sellerNote", "from": int64(0), "to": n.PrincipalCents}}); err != nil {
				return err
			}
		}
		accepted := s.now().UTC()
		n.AcceptedName = name
		document = promissoryNoteDocument(c, n, rows, accepted)
		legalFor = c
		return recordSignature(ctx, tx, s.blockPlaceholders, sellerID, name, signing, signedDocument{
			subject: models.SignatureSellerNote, dealID: &dealID, role: "seller", text: string(document), shownHash: shown,
		})
	})
	if err != nil {
		return err
	}
	s.fileLegal(ctx, legalFor, "promissory-note-"+legalFor.Reference+".txt", document)
	return nil
}

// CountersignSellerNote is the buyer signing the accepted note. The filed
// document is refreshed with both signatures. Escrow won't open until this is done.
func (s *DealStructuresService) CountersignSellerNote(ctx context.Context, buyerID, dealID uuid.UUID, signing Signing) error {
	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return err
	}
	if err := signing.checkConsent(); err != nil {
		return err
	}
	name, err := signatureName(signing.SignedName)
	if err != nil {
		return err
	}
	var document []byte
	var legalFor repos.DealLegalContext
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.lockDealRole(ctx, tx, dealID, buyerID)
		if err != nil {
			return err
		}
		if role != "buyer" {
			return errDealNotFound
		}
		if err := noteStillOpen(ctx, tx, d, "The seller note can only be countersigned before the deal is funded."); err != nil {
			return err
		}
		n, ok, err := repos.GetSellerNote(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !ok || n.Status != "accepted" {
			return apierr.Conflict("The seller hasn't accepted a seller note yet.")
		}
		if n.BuyerSignedAt != nil {
			return apierr.Conflict("You have already countersigned this seller note.")
		}
		if ok, err := repos.CountersignSellerNote(ctx, tx, dealID, name); err != nil {
			return err
		} else if !ok {
			return apierr.Conflict("The seller note changed while you were reading it. Review it again.")
		}
		rows, err := repos.ListInstallments(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, buyerID, "deal.seller_note_countersigned", "deal", dealID, map[string]any{}); err != nil {
			return err
		}
		c, err := repos.DealLegalFor(ctx, tx, dealID)
		if err != nil {
			return err
		}
		// The buyer signs the note as the seller accepted it, which is what they were shown.
		if err := recordSignature(ctx, tx, s.blockPlaceholders, buyerID, name, signing, signedDocument{
			subject: models.SignatureSellerNote, dealID: &dealID, role: "buyer",
			text: string(promissoryNoteDocument(c, n, rows, *n.AcceptedAt)),
		}); err != nil {
			return err
		}
		now := s.now().UTC()
		n.BuyerSignedName, n.BuyerSignedAt = name, &now
		document = promissoryNoteDocument(c, n, rows, *n.AcceptedAt)
		legalFor = c
		return nil
	})
	if err != nil {
		return err
	}
	s.fileLegal(ctx, legalFor, "promissory-note-"+legalFor.Reference+"-countersigned.txt", document)
	return nil
}

// amortize returns the level-payment schedule for a note. Interest is charged
// on the balance each period; the last payment clears what's left. The
// principal parts sum exactly to the principal.
func amortize(principal int64, rateBps, termMonths int, frequency string, start time.Time) ([]repos.InstallmentRow, error) {
	perYear, monthsPer := 12, 1
	if frequency == "quarterly" {
		perYear, monthsPer = 4, 3
	}
	if termMonths%monthsPer != 0 {
		return nil, apierr.Validation("The term doesn't fit the payment frequency.")
	}
	n := termMonths / monthsPer
	r := float64(rateBps) / 10000 / float64(perYear)
	var payment float64
	if r == 0 {
		payment = float64(principal) / float64(n)
	} else {
		payment = float64(principal) * r / (1 - math.Pow(1+r, -float64(n)))
	}
	rows := make([]repos.InstallmentRow, 0, n)
	balance := float64(principal)
	for k := 1; k <= n; k++ {
		interest := math.Round(balance * r)
		princPart := payment - interest
		if k == n {
			princPart = balance
		}
		princPart = math.Round(princPart)
		if princPart > balance {
			princPart = balance
		}
		rows = append(rows, repos.InstallmentRow{
			Seq:            k,
			DueOn:          addMonths(start, k*monthsPer),
			PrincipalCents: int64(princPart),
			InterestCents:  int64(interest),
		})
		balance -= princPart
	}
	return rows, nil
}

// ConfirmInstallment records a party's confirmation that a payment was made.
func (s *DealStructuresService) ConfirmInstallment(ctx context.Context, userID, dealID, installmentID uuid.UUID) error {
	_, role, err := s.dealRole(ctx, s.pool, dealID, userID)
	if err != nil {
		return err
	}
	ok, err := repos.ConfirmInstallment(ctx, s.pool, installmentID, dealID, role == "buyer")
	if err != nil {
		return err
	}
	if !ok {
		return apierr.NotFound("Payment not found.")
	}
	return nil
}

// noteToSign is the note as the next signer reads it. Before the seller
// accepts, the schedule is the one an acceptance today would make.
func (s *DealStructuresService) noteToSign(c repos.DealLegalContext, n repos.SellerNoteRow, installments []repos.InstallmentRow) (string, error) {
	if n.AcceptedAt != nil {
		return string(promissoryNoteDocument(c, n, installments, *n.AcceptedAt)), nil
	}
	now := s.now().UTC()
	rows, err := amortize(n.PrincipalCents, n.RateBps, n.TermMonths, n.Frequency, now)
	if err != nil {
		return "", err
	}
	return string(promissoryNoteDocument(c, n, rows, now)), nil
}

// noteHash identifies the note a signer was shown (Signing.DocumentHash). Once
// the seller has accepted, that is the exact text. A proposal's due dates run
// from the day it is accepted, so its hash covers the terms and the split of
// the price, and not the dates: a note read today can be accepted tomorrow.
func noteHash(c repos.DealLegalContext, n repos.SellerNoteRow, installments []repos.InstallmentRow) (string, error) {
	if n.AcceptedAt != nil {
		return documentHash(string(promissoryNoteDocument(c, n, installments, *n.AcceptedAt))), nil
	}
	undated := time.Unix(0, 0).UTC()
	rows, err := amortize(n.PrincipalCents, n.RateBps, n.TermMonths, n.Frequency, undated)
	if err != nil {
		return "", err
	}
	return documentHash(string(promissoryNoteDocument(c, n, rows, undated)), formatMoneyIn(c.PriceCents, c.Currency)), nil
}

// ---- 28.3 earnout --------------------------------------------------------------

// EarnoutInput is the buyer's proposal. Kind is revenue_share or mrr_target.
type EarnoutInput struct {
	Kind           string `json:"kind"`
	PercentBps     *int   `json:"percentBps"`
	TargetMRRCents *int64 `json:"targetMrrCents"`
	AmountCents    *int64 `json:"amountCents"`
	Months         int    `json:"months"`
	IntervalMonths int    `json:"intervalMonths"`
}

// ProposeEarnout is the buyer offering a part of the price that depends on the
// business after close.
func (s *DealStructuresService) ProposeEarnout(ctx context.Context, buyerID, dealID uuid.UUID, in EarnoutInput) error {
	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return err
	}
	if err := validateEarnout(in); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.lockDealRole(ctx, tx, dealID, buyerID)
		if err != nil {
			return err
		}
		if role != "buyer" {
			return errDealNotFound
		}
		// Measurements use the revenue Product Exit imports, and nothing imports a
		// channel's: every one would come out as zero.
		if isChannel(d.AssetType) {
			return apierr.Conflict("An earnout isn't available for a channel, because Product Exit can't measure its revenue after the sale.")
		}
		if postCloseStatuses[d.Status] || d.Status == models.DealCancelled || d.Status == models.DealRefunded {
			return apierr.Conflict("An earnout has to be agreed before the deal completes.")
		}
		ok, err := repos.ProposeEarnout(ctx, tx, dealID, buyerID, repos.EarnoutRow{
			Kind: in.Kind, PercentBps: in.PercentBps, TargetMRRCents: in.TargetMRRCents, AmountCents: in.AmountCents,
			Months: in.Months, IntervalMonths: in.IntervalMonths,
		})
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("This deal's earnout is already agreed.")
		}
		return repos.AddAudit(ctx, tx, buyerID, "deal.earnout_proposed", "deal", dealID, map[string]any{"kind": in.Kind})
	})
}

func validateEarnout(in EarnoutInput) error {
	if in.Months < 3 || in.Months > 36 {
		return apierr.Validation("An earnout runs for 3 to 36 months.")
	}
	if in.IntervalMonths != 3 && in.IntervalMonths != 6 {
		return apierr.Validation("Measure every 3 or 6 months.")
	}
	if in.Months%in.IntervalMonths != 0 {
		return apierr.Validation("The earnout length has to be a whole number of measurement periods.")
	}
	switch in.Kind {
	case "revenue_share":
		if in.PercentBps == nil || *in.PercentBps < 1 || *in.PercentBps > 5000 {
			return apierr.Validation("A revenue share is between 0.01% and 50%.")
		}
	case "mrr_target":
		if in.TargetMRRCents == nil || *in.TargetMRRCents <= 0 || in.AmountCents == nil || *in.AmountCents <= 0 {
			return apierr.Validation("An MRR target needs a target and an amount, both above zero.")
		}
	default:
		return apierr.Validation("An earnout is a revenue share or an MRR target.")
	}
	return nil
}

// AcceptEarnout is the seller agreeing to the earnout by signing it.
func (s *DealStructuresService) AcceptEarnout(ctx context.Context, sellerID, dealID uuid.UUID, signing Signing) error {
	if err := requireVerifiedEmail(ctx, s.pool, sellerID); err != nil {
		return err
	}
	if err := signing.checkConsent(); err != nil {
		return err
	}
	name, err := signatureName(signing.SignedName)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.lockDealRole(ctx, tx, dealID, sellerID)
		if err != nil {
			return err
		}
		if role != "seller" {
			return errDealNotFound
		}
		if postCloseStatuses[d.Status] || d.Status == models.DealCancelled || d.Status == models.DealRefunded {
			return apierr.Conflict("An earnout has to be agreed before the deal completes.")
		}
		// Accepting first locks the row, so the terms read next are the ones signed.
		ok, err := repos.AcceptEarnout(ctx, tx, dealID, name)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("There is no earnout waiting for your answer.")
		}
		e, ok, err := repos.GetEarnout(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !ok || e.AcceptedAt == nil {
			return fmt.Errorf("accepted earnout is missing")
		}
		c, err := repos.DealLegalFor(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if err := recordSignature(ctx, tx, s.blockPlaceholders, sellerID, name, signing, signedDocument{
			subject: models.SignatureEarnout, dealID: &dealID, role: "seller", text: string(earnoutDocument(c, e)),
			shownHash: earnoutHash(c, e),
		}); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, sellerID, "deal.earnout_accepted", "deal", dealID, map[string]any{})
	})
}

// ConfirmMeasurement records a party's confirmation of an earnout payment.
func (s *DealStructuresService) ConfirmMeasurement(ctx context.Context, userID, dealID, measurementID uuid.UUID) error {
	_, role, err := s.dealRole(ctx, s.pool, dealID, userID)
	if err != nil {
		return err
	}
	ok, err := repos.ConfirmMeasurement(ctx, s.pool, measurementID, dealID, role == "buyer")
	if err != nil {
		return err
	}
	if !ok {
		return apierr.Conflict("That measurement isn't ready to confirm.")
	}
	return nil
}

// earnoutHash identifies the earnout the seller was shown: its terms, before
// their own acceptance is written on it.
func earnoutHash(c repos.DealLegalContext, e repos.EarnoutRow) string {
	e.AcceptedName, e.AcceptedAt = "", nil
	return documentHash(string(earnoutDocument(c, e)))
}

// earnoutResult is what one measurement found.
type earnoutResult struct {
	mrr, trailing int64
	achieved      bool
	payment       int64
}

// measure works out one earnout measurement from the product's metrics for the
// full calendar months before measureOn's own: as many as the interval, so
// consecutive measurements neither overlap nor leave a gap, and a late run gives
// the same answer. A target looks at the last of them. ok is false while a month
// it needs has no figures: no figures is not the same as no revenue. For each
// month a connector the buyer linked after the sale wins over the seller's
// (repos.MetricSeries); the seller's connector, held only while a measurement is
// due, fills the months the buyer's doesn't cover (F-19).
func (s *DealStructuresService) measure(ctx context.Context, e repos.EarnoutRow, productID uuid.UUID, measureOn time.Time) (r earnoutResult, ok bool, err error) {
	series, err := repos.MetricSeries(ctx, s.pool, productID, monthOf(measureOn))
	if err != nil {
		return r, false, err
	}
	months := map[time.Time]saasmetrics.Month{}
	for _, m := range series.Months {
		months[monthOf(m.Period)] = m
	}
	last, haveLast := months[monthOf(measureOn).AddDate(0, -1, 0)]
	r.mrr = last.MRRCents
	haveAll := true
	for i := 1; i <= e.IntervalMonths; i++ {
		m, found := months[monthOf(measureOn).AddDate(0, -i, 0)]
		haveAll = haveAll && found
		r.trailing += m.RevenueCents
	}
	switch e.Kind {
	case "mrr_target":
		r.achieved = r.mrr >= *e.TargetMRRCents
		if r.achieved {
			r.payment = *e.AmountCents
		}
		return r, haveLast, nil
	case "revenue_share":
		r.payment = r.trailing * int64(*e.PercentBps) / 10000
		r.achieved = r.payment > 0
		return r, haveAll, nil
	default:
		return r, false, fmt.Errorf("unknown earnout kind %q", e.Kind)
	}
}

// monthOf is the first day of t's month.
func monthOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// addMonths is AddDate for months that stays in the month it lands in: a month
// after 31 January is the last day of February, not 3 March.
func addMonths(t time.Time, months int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, t.Location())
	return first.AddDate(0, 0, min(t.Day(), first.AddDate(0, 1, -1).Day())-1)
}

// ---- 28.4 transition plan and support tracker -------------------------------

// TransitionPlanInput is the seller's proposed support.
type TransitionPlanInput struct {
	HoursPerWeek  float64  `json:"hoursPerWeek"`
	DurationWeeks int      `json:"durationWeeks"`
	Channels      []string `json:"channels"`
	Tasks         []string `json:"tasks"`
}

// SaveTransitionPlan replaces the plan. It can change until the deal is cancelled or refunded.
func (s *DealStructuresService) SaveTransitionPlan(ctx context.Context, sellerID, dealID uuid.UUID, in TransitionPlanInput) error {
	if in.HoursPerWeek <= 0 || in.HoursPerWeek > 80 {
		return apierr.Validation("Hours per week must be more than 0 and at most 80.")
	}
	if in.DurationWeeks < 1 || in.DurationWeeks > 104 {
		return apierr.Validation("The support runs for 1 to 104 weeks.")
	}
	channels, err := cleanChoices(in.Channels, []string{"email", "call", "video", "chat"})
	if err != nil {
		return err
	}
	tasks := make([]string, 0, len(in.Tasks))
	for _, t := range in.Tasks {
		if t = strings.TrimSpace(t); t != "" {
			if len([]rune(t)) > 200 {
				return apierr.Validation("Keep each task under 200 characters.")
			}
			tasks = append(tasks, t)
		}
	}
	if len(tasks) > 20 {
		return apierr.Validation("List at most 20 tasks.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.dealRole(ctx, tx, dealID, sellerID)
		if err != nil {
			return err
		}
		if role != "seller" {
			return errDealNotFound
		}
		if d.Status == models.DealCancelled || d.Status == models.DealRefunded {
			return apierr.Conflict("This deal is closed, so its support plan can't change.")
		}
		stored, _, err := repos.GetTransitionPlan(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if err := requireCleanText(addedText(stored.Tasks, tasks)...); err != nil {
			return err
		}
		return repos.SaveTransitionPlan(ctx, tx, dealID, sellerID, repos.TransitionPlanRow{
			HoursPerWeek: in.HoursPerWeek, DurationWeeks: in.DurationWeeks, Channels: channels, Tasks: tasks,
		})
	})
}

func cleanChoices(in []string, allowed []string) ([]string, error) {
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, c := range in {
		c = strings.TrimSpace(c)
		if !ok[c] {
			return nil, apierr.Validation("Choose from: " + strings.Join(allowed, ", ") + ".")
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out, nil
}

// LogSupportSession is the seller recording support given after close.
func (s *DealStructuresService) LogSupportSession(ctx context.Context, sellerID, dealID uuid.UUID, hours float64, sessionOn, notes string) (uuid.UUID, error) {
	if hours <= 0 || hours > 24 {
		return uuid.Nil, apierr.Validation("A session is more than 0 and up to 24 hours.")
	}
	on, err := time.Parse("2006-01-02", strings.TrimSpace(sessionOn))
	if err != nil {
		return uuid.Nil, apierr.Validation("Use the session date as YYYY-MM-DD.")
	}
	notes = strings.TrimSpace(notes)
	if err := checkLen("Notes", notes, 0, 1000); err != nil {
		return uuid.Nil, err
	}
	if err := requireCleanText(notes); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, role, err := s.dealRole(ctx, tx, dealID, sellerID)
		if err != nil {
			return err
		}
		if role != "seller" {
			return errDealNotFound
		}
		if !postCloseStatuses[d.Status] {
			return apierr.Conflict("Support is logged after the deal completes.")
		}
		id, err = repos.InsertSupportSession(ctx, tx, dealID, sellerID, hours, on, notes)
		return err
	})
	return id, err
}

// ConfirmSupportSession is the buyer confirming a logged session took place.
func (s *DealStructuresService) ConfirmSupportSession(ctx context.Context, buyerID, dealID, sessionID uuid.UUID) error {
	_, role, err := s.dealRole(ctx, s.pool, dealID, buyerID)
	if err != nil {
		return err
	}
	if role != "buyer" {
		return errDealNotFound
	}
	ok, err := repos.ConfirmSupportSession(ctx, s.pool, sessionID, dealID)
	if err != nil {
		return err
	}
	if !ok {
		return apierr.NotFound("Session not found.")
	}
	return nil
}

// ---- the deal room view -----------------------------------------------------

// Structures returns the deal's shape for its parties. Non-parties get a 404.
func (s *DealStructuresService) Structures(ctx context.Context, userID, dealID uuid.UUID) (models.DealStructures, error) {
	d, _, err := s.dealRole(ctx, s.pool, dealID, userID)
	if err != nil {
		return models.DealStructures{}, err
	}
	out := models.DealStructures{SaleType: d.SaleType, Installments: []models.Installment{}, Measurements: []models.EarnoutMeasurement{},
		SupportSessions: []models.SupportSession{}}
	if j, at, ok, err := repos.GetDisclosure(ctx, s.pool, dealID); err != nil {
		return out, err
	} else if ok {
		out.Disclosure = &models.SaleDisclosure{Jurisdiction: j, ConfirmedAt: at.UTC().Format(time.RFC3339)}
	}
	if n, ok, err := repos.GetSellerNote(ctx, s.pool, dealID); err != nil {
		return out, err
	} else if ok {
		upfront := d.AmountCents - n.PrincipalCents
		// The success fee is on the full price. The part on the note is invoiced to the seller once the deal completes.
		deferred := feeCents(d.AmountCents, d.FeeBps) - feeCents(upfront, d.FeeBps)
		sn := &models.SellerNote{PrincipalCents: n.PrincipalCents, RateBps: n.RateBps, TermMonths: n.TermMonths,
			Frequency: n.Frequency, Status: n.Status, UpfrontCents: upfront, DeferredFeeCents: deferred, AcceptedName: n.AcceptedName,
			BuyerSignedName: n.BuyerSignedName}
		if n.AcceptedAt != nil {
			sn.AcceptedAt = n.AcceptedAt.UTC().Format(time.RFC3339)
		}
		if n.BuyerSignedAt != nil {
			sn.BuyerSignedAt = n.BuyerSignedAt.UTC().Format(time.RFC3339)
		}
		out.SellerNote = sn
		insts, err := repos.ListInstallments(ctx, s.pool, dealID)
		if err != nil {
			return out, err
		}
		for _, r := range insts {
			out.Installments = append(out.Installments, installmentView(r))
		}
		c, err := repos.DealLegalFor(ctx, s.pool, dealID)
		if err != nil {
			return out, err
		}
		if sn.DocumentText, err = s.noteToSign(c, n, insts); err != nil {
			return out, err
		}
		if sn.DocumentHash, err = noteHash(c, n, insts); err != nil {
			return out, err
		}
	}
	if e, ok, err := repos.GetEarnout(ctx, s.pool, dealID); err != nil {
		return out, err
	} else if ok {
		ev := &models.Earnout{Kind: e.Kind, PercentBps: e.PercentBps, TargetMRRCents: e.TargetMRRCents, AmountCents: e.AmountCents,
			Months: e.Months, IntervalMonths: e.IntervalMonths, Status: e.Status}
		if e.AcceptedAt != nil {
			at := e.AcceptedAt.UTC().Format(time.RFC3339)
			ev.AcceptedAt = &at
		}
		ev.AcceptedName = e.AcceptedName
		c, err := repos.DealLegalFor(ctx, s.pool, dealID)
		if err != nil {
			return out, err
		}
		ev.DocumentText, ev.DocumentHash = string(earnoutDocument(c, e)), earnoutHash(c, e)
		out.Earnout = ev
		ms, err := repos.ListMeasurements(ctx, s.pool, dealID)
		if err != nil {
			return out, err
		}
		for _, m := range ms {
			out.Measurements = append(out.Measurements, measurementView(m))
		}
	}
	if p, ok, err := repos.GetTransitionPlan(ctx, s.pool, dealID); err != nil {
		return out, err
	} else if ok {
		sessions, err := repos.ListSupportSessions(ctx, s.pool, dealID)
		if err != nil {
			return out, err
		}
		tp := &models.TransitionPlan{HoursPerWeek: p.HoursPerWeek, DurationWeeks: p.DurationWeeks, Channels: p.Channels, Tasks: p.Tasks,
			HoursAgreed: p.HoursPerWeek * float64(p.DurationWeeks)}
		for _, sess := range sessions {
			tp.HoursLogged += sess.Hours
			if sess.BuyerConfirmedAt != nil {
				tp.HoursUsed += sess.Hours
			}
			out.SupportSessions = append(out.SupportSessions, models.SupportSession{
				ID: sess.ID.String(), Hours: sess.Hours, SessionOn: sess.SessionOn.Format("2006-01-02"), Notes: sess.Notes,
				BuyerConfirmedAt: timeString(sess.BuyerConfirmedAt),
			})
		}
		out.TransitionPlan = tp
	}
	return out, nil
}

func installmentView(r repos.InstallmentRow) models.Installment {
	return models.Installment{
		ID: r.ID.String(), Seq: r.Seq, DueOn: r.DueOn.Format("2006-01-02"),
		PrincipalCents: r.PrincipalCents, InterestCents: r.InterestCents, AmountCents: r.PrincipalCents + r.InterestCents,
		BuyerConfirmedAt: timeString(r.BuyerConfirmedAt), SellerConfirmedAt: timeString(r.SellerConfirmedAt), PaidAt: timeString(r.PaidAt),
	}
}

func measurementView(m repos.MeasurementRow) models.EarnoutMeasurement {
	return models.EarnoutMeasurement{
		ID: m.ID.String(), Seq: m.Seq, MeasureOn: m.MeasureOn.Format("2006-01-02"), Status: m.Status,
		MRRCents: m.MRRCents, TrailingRevenueCents: m.TrailingRevenueCents, Achieved: m.Achieved, PaymentCents: m.PaymentCents,
		BuyerConfirmedAt: timeString(m.BuyerConfirmedAt), SellerConfirmedAt: timeString(m.SellerConfirmedAt), PaidAt: timeString(m.PaidAt),
	}
}

func timeString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// ---- background job ---------------------------------------------------------

// RunSchedules sends payment reminders three days before an instalment falls
// due, and measures earnouts on their dates. Every instance may run it: rows
// are marked once, so a reminder or measurement isn't repeated.
func (s *DealStructuresService) RunSchedules(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	loop := metrics.NewLoop("deal_schedules", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loop.Run(ctx, func(ctx context.Context) {
				s.RunOnce(ctx)
			})
		}
	}
}

// RunOnce does one pass of the reminders and measurements.
func (s *DealStructuresService) RunOnce(ctx context.Context) {
	now := s.now().UTC()
	safego.Run(ctx, "installment reminders", func() {
		s.remindInstallments(ctx, now)
	})
	safego.Run(ctx, "earnout measurements", func() {
		s.measureEarnouts(ctx, now)
	})
	safego.Run(ctx, "seller note fee billing", func() {
		s.billFeeReceivables(ctx)
	})
	safego.Run(ctx, "broker fee billing", func() {
		s.billBrokerFees(ctx)
	})
}

// billFeeReceivables invoices sellers for the fee on a seller note once the
// deal has completed. It does nothing unless platform_settings.seller_note_fee_billing
// is on and Stripe is configured. Each step uses an idempotency key derived
// from the deal, so a run that fails part way can be repeated safely.
func (s *DealStructuresService) billFeeReceivables(ctx context.Context) {
	if s.billing == nil {
		return
	}
	var enabled bool
	if err := repos.GetSetting(ctx, s.pool, "seller_note_fee_billing", &enabled); err != nil || !enabled {
		scheduleFailed(ctx, "seller note fee billing", err)
		return
	}
	client, _ := s.billing.stripeConfig()
	if client == nil {
		return
	}
	due, err := repos.DueFeeReceivables(ctx, s.pool, 50)
	if err != nil {
		scheduleFailed(ctx, "seller note fee billing", err)
		return
	}
	for _, f := range due {
		if err := s.billFee(ctx, client, f); err != nil {
			metrics.Fail(ctx, fmt.Errorf("seller note fee invoice: %w", err))
			slog.ErrorContext(ctx, "seller note fee invoice failed", "deal", f.DealID, "err", err)
		}
	}
}

func (s *DealStructuresService) billFee(ctx context.Context, client *stripebilling.Client, f repos.FeeReceivableRow) error {
	customerID, err := s.billing.ensureCustomer(ctx, client, f.SellerID)
	if err != nil {
		return err
	}
	c, err := repos.DealLegalFor(ctx, s.pool, f.DealID)
	if err != nil {
		return err
	}
	currency := strings.ToLower(f.Currency)
	key := f.DealID.String()
	autoTax, err := s.billing.automaticTax(ctx)
	if err != nil {
		return err
	}
	invoiceID, err := client.CreateInvoice(ctx, customerID, currency, feeInvoiceDays, autoTax,
		map[string]string{"deal_id": key, "kind": "seller_note_fee"}, "fee-invoice-"+key)
	if err != nil {
		return billingStripeFailure(ctx, "create fee invoice", err)
	}
	if err := client.CreateInvoiceItem(ctx, customerID, invoiceID, f.AmountCents, currency,
		"Product Exit success fee on the seller note, deal "+c.Reference, "fee-item-"+key); err != nil {
		return billingStripeFailure(ctx, "create fee invoice item", err)
	}
	if err := client.FinalizeInvoice(ctx, invoiceID, "fee-finalize-"+key); err != nil {
		return billingStripeFailure(ctx, "finalise fee invoice", err)
	}
	if err := client.SendInvoice(ctx, invoiceID, "fee-send-"+key); err != nil {
		return billingStripeFailure(ctx, "send fee invoice", err)
	}
	_, err = repos.MarkFeeBilled(ctx, s.pool, f.DealID, invoiceID)
	return err
}

// feeInvoiceDays is how long the seller has to pay the fee invoice.
const feeInvoiceDays = 14

func (s *DealStructuresService) remindInstallments(ctx context.Context, now time.Time) {
	due, err := repos.DueInstallmentReminders(ctx, s.pool, now.AddDate(0, 0, 3))
	if err != nil {
		scheduleFailed(ctx, "installment reminders", err)
		return
	}
	for _, r := range due {
		ok, err := repos.MarkInstallmentReminded(ctx, s.pool, r.ID)
		if err != nil || !ok {
			scheduleFailed(ctx, "installment reminders", err)
			continue
		}
		d, err := repos.GetDeal(ctx, s.pool, r.DealID)
		if err != nil {
			scheduleFailed(ctx, "installment reminders", err)
			continue
		}
		data := map[string]string{"Reference": d.Reference, "Amount": moneyWithCents(r.PrincipalCents+r.InterestCents, d.Currency), "DueOn": r.DueOn.Format("2 January 2006")}
		s.emailParties(ctx, d, emailtpl.DealInstallmentDue, data)
	}
}

const (
	earnoutImportWait  = 48 * time.Hour     // connectors import once a day
	earnoutNoticeAfter = 7 * 24 * time.Hour // then the parties hear that figures are missing
)

// notifyEarnoutWaiting tells both parties, once per measurement, that it can't be
// taken because months it needs have no revenue figures.
func notifyEarnoutWaiting(ctx context.Context, pool *pgxpool.Pool, m repos.MeasurementRow) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return notifyDeal(ctx, tx, m.DealID, dealNote{
			key: emailtpl.DealEarnoutWaiting, to: []string{"buyer", "seller"}, suffix: ":" + m.ID.String(),
			title: "{Listing}: the earnout is waiting for revenue figures",
			body:  "Product Exit has no revenue for part of the period. The buyer can connect a revenue source.",
			extra: map[string]string{"Date": m.MeasureOn.Format("2 January 2006")},
		})
	})
}

func (s *DealStructuresService) measureEarnouts(ctx context.Context, now time.Time) {
	due, err := repos.DueMeasurements(ctx, s.pool, now)
	if err != nil {
		scheduleFailed(ctx, "earnout measurements", err)
		return
	}
	for _, m := range due {
		// The month before is imported in full only once it is over.
		if now.Before(monthOf(m.MeasureOn).Add(earnoutImportWait)) {
			continue
		}
		d, err := repos.GetDeal(ctx, s.pool, m.DealID)
		if err != nil {
			scheduleFailed(ctx, "earnout measurements", err)
			continue
		}
		e, ok, err := repos.GetEarnout(ctx, s.pool, m.DealID)
		if err != nil || !ok {
			scheduleFailed(ctx, "earnout measurements", err)
			continue
		}
		productID, err := repos.DealProductID(ctx, s.pool, m.DealID)
		if err != nil {
			scheduleFailed(ctx, "earnout measurements", err)
			continue
		}
		r, ok, err := s.measure(ctx, e, productID, m.MeasureOn)
		if err != nil {
			scheduleFailed(ctx, "earnout measurements", err)
			continue
		}
		if !ok {
			if now.Sub(m.MeasureOn) >= earnoutNoticeAfter {
				if err := notifyEarnoutWaiting(ctx, s.pool, m); err != nil {
					scheduleFailed(ctx, "earnout measurements", err)
				}
			}
			continue
		}
		ok, err = repos.SetMeasurementResult(ctx, s.pool, m.ID, r.mrr, r.trailing, r.achieved, r.payment)
		if err != nil || !ok {
			scheduleFailed(ctx, "earnout measurements", err)
			continue
		}
		data := map[string]string{"Reference": d.Reference, "Amount": moneyWithCents(r.payment, d.Currency), "Date": m.MeasureOn.Format("2 January 2006")}
		s.emailParties(ctx, d, emailtpl.DealEarnoutMeasured, data)
	}
}

// emailParties tells both parties about a schedule event. Nothing names the other party's email.
func (s *DealStructuresService) emailParties(ctx context.Context, d models.Deal, key string, data map[string]string) {
	for _, id := range []uuid.UUID{d.Buyer.ID, d.Seller.ID} {
		u, err := repos.GetUserByID(ctx, s.pool, id)
		if err != nil {
			scheduleFailed(ctx, "deal party email", err)
			continue
		}
		s.auth.sendAsync(ctx, u, key, data)
	}
}

// scheduleFailed records an error a scheduled deal task carries on from. A nil
// error (nothing to do) and a missing optional setting are not failures.
func scheduleFailed(ctx context.Context, task string, err error) {
	if err == nil || errors.Is(err, repos.ErrNotFound) || ctx.Err() != nil {
		return
	}
	metrics.Fail(ctx, fmt.Errorf("%s: %w", task, err))
	slog.ErrorContext(ctx, "deal schedule failed", "task", task, "err", err)
}

// moneyWithCents formats a payment for an email, always with its cents:
// "$4210.00" or "EUR 4210.00".
func moneyWithCents(cents int64, currency string) string {
	s := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	if currency == "USD" {
		return "$" + s
	}
	return currency + " " + s
}
