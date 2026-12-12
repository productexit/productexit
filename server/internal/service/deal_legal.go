package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
)

// WithDataRoom lets the service place generated documents in the data room's Legal folder.
func (s *DealStructuresService) WithDataRoom(d *DataRoomService) *DealStructuresService {
	s.dataRoom = d
	return s
}

// disclosureDocument is the seller's disclosure for a share sale, as the buyer reads it in the data room.
func disclosureDocument(c repos.DealLegalContext, jurisdiction string, when time.Time) []byte {
	return []byte(fmt.Sprintf(`Share sale disclosure

Deal: %s
Seller: %s
Buyer: %s
Date: %s

The seller states that the company is registered in %s, and that it has no liabilities that have not been disclosed to the buyer.

This is a statement made by the seller for the buyer's due diligence. Product Exit records it and does not verify it.
`, c.Reference, c.SellerName, c.BuyerName, when.Format("2 January 2006"), jurisdiction))
}

// promissoryNoteDocument is the seller note as both parties accepted it, with its payment schedule.
// It is a plain-text record of the agreed terms, to be reviewed by counsel before reliance.
// Once the buyer countersigns, the buyer's signature is included too.
func promissoryNoteDocument(c repos.DealLegalContext, n repos.SellerNoteRow, installments []repos.InstallmentRow, accepted time.Time) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "Promissory note (seller financing)\n\n")
	fmt.Fprintf(&b, "Deal: %s\nSeller: %s\nBuyer: %s\n", c.Reference, c.SellerName, c.BuyerName)
	// A proposal not yet signed by the seller has no acceptance to show.
	if n.AcceptedName != "" {
		fmt.Fprintf(&b, "Accepted by the seller as: %s\nAccepted on: %s\n", n.AcceptedName, accepted.Format("2 January 2006"))
	}
	if n.BuyerSignedAt != nil {
		fmt.Fprintf(&b, "Countersigned by the buyer as: %s\nCountersigned on: %s\n",
			n.BuyerSignedName, n.BuyerSignedAt.Format("2 January 2006"))
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Principal: %s\nInterest: %.2f%% a year\nTerm: %d months\nPayments: %s\n\n",
		formatMoneyIn(n.PrincipalCents, c.Currency), float64(n.RateBps)/100, n.TermMonths, n.Frequency)
	if n.AcceptedName == "" {
		// The due dates below are the ones an acceptance on this day would set.
		fmt.Fprintf(&b, "Schedule if accepted on %s (the due dates run from the day the seller accepts)\n", accepted.Format("2 January 2006"))
	} else {
		b.WriteString("Schedule\n")
	}
	for _, r := range installments {
		fmt.Fprintf(&b, "%2d. due %s  principal %s  interest %s  total %s\n", r.Seq, r.DueOn.Format("2006-01-02"),
			formatMoneyIn(r.PrincipalCents, c.Currency), formatMoneyIn(r.InterestCents, c.Currency),
			formatMoneyIn(r.PrincipalCents+r.InterestCents, c.Currency))
	}
	b.WriteString("\nProduct Exit does not collect these payments. The parties pay each other directly and confirm each payment in the deal room.\n")
	b.WriteString("This record is not legal advice. Have counsel review it before you rely on it.\n")
	return []byte(b.String())
}

// earnoutDocument is the earnout's terms as the seller signs them. It records
// the terms only; the sale agreements say an accepted earnout is part of them.
func earnoutDocument(c repos.DealLegalContext, e repos.EarnoutRow) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "Earnout\n\nDeal: %s\nSeller: %s\nBuyer: %s\n", c.Reference, c.SellerName, c.BuyerName)
	if e.AcceptedName != "" && e.AcceptedAt != nil {
		fmt.Fprintf(&b, "Accepted by the seller as: %s\nAccepted on: %s\n", e.AcceptedName, e.AcceptedAt.UTC().Format("2 January 2006"))
	}
	b.WriteString("\n")
	switch {
	case e.PercentBps != nil:
		fmt.Fprintf(&b, "Payment: a revenue share of %d.%02d%% of the revenue in each measurement period.\n", *e.PercentBps/100, *e.PercentBps%100)
	case e.TargetMRRCents != nil && e.AmountCents != nil:
		fmt.Fprintf(&b, "Payment: %s at each measurement where monthly recurring revenue is at least %s.\n",
			formatMoneyIn(*e.AmountCents, c.Currency), formatMoneyIn(*e.TargetMRRCents, c.Currency))
	}
	fmt.Fprintf(&b, "Measured every %s over %s from the completion of the sale.\n", plural(e.IntervalMonths, "month"), plural(e.Months, "month"))
	b.WriteString("\nProduct Exit does not collect these payments. The parties pay each other directly and confirm each payment in the deal room.\n")
	b.WriteString("This record is not legal advice. Have counsel review it before you rely on it.\n")
	return []byte(b.String())
}

// fileLegalTimeout bounds filing one document after its transaction committed.
const fileLegalTimeout = 30 * time.Second

// fileLegal puts a copy of a document the platform wrote in the product's Legal
// folder, on behalf of the deal's seller, whoever's signature completed it. What
// was signed is already committed (and the parties get their executed copies),
// so a failure here is reported and logged but never returned: the signer must
// not be told that a saved signature failed.
func (s *DealStructuresService) fileLegal(ctx context.Context, c repos.DealLegalContext, filename string, body []byte) {
	if s.dataRoom == nil {
		return
	}
	// The signer closing the page must not lose the copy.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileLegalTimeout)
	defer cancel()
	if err := s.publishLegal(ctx, c.SellerID, c.ProductID, filename, body); err != nil {
		metrics.Fail(ctx, fmt.Errorf("filing a deal document: %w", err))
		slog.ErrorContext(ctx, "deal document was not filed in the data room", "deal", c.Reference, "file", filename, "err", err)
	}
}

// publishLegal stores a generated document in the product's Legal folder. The
// owner is the uploader. Use fileLegal.
func (s *DealStructuresService) publishLegal(ctx context.Context, ownerID, productID uuid.UUID, filename string, body []byte) error {
	if err := repos.EnsureDataRoomFolders(ctx, s.pool, productID); err != nil {
		return err
	}
	folders, err := repos.DataRoomFolders(ctx, s.pool, productID)
	if err != nil {
		return err
	}
	var legal *uuid.UUID
	for i := range folders {
		if strings.EqualFold(folders[i].Name, "Legal") {
			id := folders[i].ID
			legal = &id
		}
	}
	if legal == nil {
		return apierr.Conflict("The data room has no Legal folder yet.")
	}
	return s.dataRoom.storeFile(ctx, ownerID, productID, *legal, filename, body)
}
