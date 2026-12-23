package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/stripebilling"
)

// feeInvoice is a one-line invoice for a deal's success fee.
type feeInvoice struct {
	kind        string // metadata, and with the deal it identifies the invoice
	keyPrefix   string // of the idempotency keys
	dealID      uuid.UUID
	customerID  string
	amountCents int64
	currency    string
	autoTax     bool
	description string
	// finish is the last step, on an open invoice: send it, or mark it paid.
	finish func(invoiceID string) error
}

// issueFeeInvoice creates and finishes the invoice, picking up wherever an
// earlier attempt stopped: the invoice is looked up first, so there is never a
// second one. One that is already paid, void or written off is left as it is.
// It returns the invoice's id and whether it was paid already.
func issueFeeInvoice(ctx context.Context, client *stripebilling.Client, f feeInvoice) (id string, paid bool, err error) {
	key := f.dealID.String()
	metadata := map[string]string{"deal_id": key, "kind": f.kind}
	in, ok, err := client.FindInvoice(ctx, f.customerID, metadata)
	if err != nil {
		return "", false, billingStripeFailure(ctx, "find "+f.kind+" invoice", err)
	}
	if !ok {
		in.Status = "draft"
		if in.ID, err = client.CreateInvoice(ctx, f.customerID, f.currency, feeInvoiceDays, f.autoTax, metadata, f.keyPrefix+"-invoice-"+key); err != nil {
			return "", false, billingStripeFailure(ctx, "create "+f.kind+" invoice", err)
		}
	}
	if in.Status == "draft" {
		if !in.HasLines {
			if err := client.CreateInvoiceItem(ctx, f.customerID, in.ID, f.amountCents, f.currency, f.description, f.keyPrefix+"-item-"+key); err != nil {
				return "", false, billingStripeFailure(ctx, "create "+f.kind+" invoice item", err)
			}
		}
		if err := client.FinalizeInvoice(ctx, in.ID, f.keyPrefix+"-finalize-"+key); err != nil {
			return "", false, billingStripeFailure(ctx, "finalise "+f.kind+" invoice", err)
		}
		in.Status = "open"
	}
	if in.Status == "open" {
		if err := f.finish(in.ID); err != nil {
			return "", false, billingStripeFailure(ctx, "finish "+f.kind+" invoice", err)
		}
	}
	return in.ID, in.Status == "paid", nil
}
