package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// BrokerFeeRow is a completed deal whose success fee has not been invoiced yet.
type BrokerFeeRow struct {
	DealID      uuid.UUID
	SellerID    uuid.UUID
	AmountCents int64 // paid through escrow
	Currency    string
	FeeBps      int
}

// DueBrokerFees lists completed deals completed at or after since, with no
// fee invoice yet. It covers the fee Escrow.com collected: on the upfront part when
// there is a seller note, whose own fee is a deal_fee_receivables row. A fee that
// rounds to nothing has no invoice.
func DueBrokerFees(ctx context.Context, db DBTX, since time.Time, limit int) ([]BrokerFeeRow, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id, d.seller_id, COALESCE(d.upfront_cents, d.amount_cents), d.currency, d.fee_bps
		  FROM deals d
		 WHERE d.status = 'completed' AND d.broker_fee_invoice_id IS NULL AND COALESCE(d.upfront_cents, d.amount_cents) * d.fee_bps >= 5000
		   AND d.completed_at >= $1
		 ORDER BY d.completed_at
		 LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BrokerFeeRow
	for rows.Next() {
		var f BrokerFeeRow
		if err := rows.Scan(&f.DealID, &f.SellerID, &f.AmountCents, &f.Currency, &f.FeeBps); err != nil {
			return nil, err
		}
		f.Currency = trimCurrency(f.Currency)
		out = append(out, f)
	}
	return out, rows.Err()
}

// MarkBrokerFeeInvoiced records the invoice for a deal's success fee.
func MarkBrokerFeeInvoiced(ctx context.Context, db DBTX, dealID uuid.UUID, invoiceID string) error {
	_, err := db.Exec(ctx, `UPDATE deals SET broker_fee_invoice_id = $2 WHERE id = $1`, dealID, invoiceID)
	return err
}
