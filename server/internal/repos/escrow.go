package repos

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EscrowTx is a row of escrow_transactions.
type EscrowTx struct {
	ID           uuid.UUID
	DealID       uuid.UUID
	Provider     string
	ProviderRef  string
	Reference    string
	Status       string
	AmountCents  int64
	FeeCents     int64
	Currency     string
	BuyerAgreed  bool
	SellerAgreed bool
	SyncedAt     *time.Time
	CreatedAt    time.Time
}

const escrowSelect = `
	SELECT id, deal_id, provider, provider_ref, reference, status, amount_cents, fee_cents, currency,
	       buyer_agreed, seller_agreed, synced_at, created_at
	FROM escrow_transactions`

func scanEscrow(row interface{ Scan(...any) error }) (EscrowTx, error) {
	var e EscrowTx
	err := row.Scan(&e.ID, &e.DealID, &e.Provider, &e.ProviderRef, &e.Reference, &e.Status, &e.AmountCents,
		&e.FeeCents, &e.Currency, &e.BuyerAgreed, &e.SellerAgreed, &e.SyncedAt, &e.CreatedAt)
	e.Currency = strings.TrimSpace(e.Currency)
	return e, translate(err)
}

// LatestEscrow returns the deal's newest escrow transaction. ErrNotFound if none.
func LatestEscrow(ctx context.Context, db DBTX, dealID uuid.UUID) (EscrowTx, error) {
	return scanEscrow(db.QueryRow(ctx, escrowSelect+` WHERE deal_id = $1 ORDER BY created_at DESC, id LIMIT 1`, dealID))
}

// LiveEscrow returns the deal's transaction that is not cancelled, locked.
// ErrNotFound if there is none.
func LiveEscrow(ctx context.Context, db DBTX, dealID uuid.UUID) (EscrowTx, error) {
	return scanEscrow(db.QueryRow(ctx, escrowSelect+` WHERE deal_id = $1 AND status <> 'cancelled' FOR UPDATE`, dealID))
}

// EscrowByProviderRef finds a transaction by the provider's id.
func EscrowByProviderRef(ctx context.Context, db DBTX, provider, ref string) (EscrowTx, error) {
	return scanEscrow(db.QueryRow(ctx, escrowSelect+` WHERE provider = $1 AND provider_ref = $2`, provider, ref))
}

// LockEscrow loads a transaction by id with a row lock.
func LockEscrow(ctx context.Context, db DBTX, id uuid.UUID) (EscrowTx, error) {
	return scanEscrow(db.QueryRow(ctx, escrowSelect+` WHERE id = $1 FOR UPDATE`, id))
}

// EscrowAttempts counts every transaction opened for the deal, cancelled ones included.
func EscrowAttempts(ctx context.Context, db DBTX, dealID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM escrow_transactions WHERE deal_id = $1`, dealID).Scan(&n)
	return n, err
}

// OpenEscrows lists pending and funded transactions not synced since before,
// least recently synced first.
func OpenEscrows(ctx context.Context, db DBTX, before time.Time, limit int) ([]EscrowTx, error) {
	rows, err := db.Query(ctx, escrowSelect+`
		WHERE status IN ('pending', 'funded') AND (synced_at IS NULL OR synced_at < $1)
		ORDER BY synced_at NULLS FIRST LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EscrowTx{}
	for rows.Next() {
		e, err := scanEscrow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// InsertEscrow records a transaction opened with the provider.
func InsertEscrow(ctx context.Context, db DBTX, e EscrowTx, createdBy uuid.UUID) error {
	_, err := db.Exec(ctx, `
		INSERT INTO escrow_transactions (deal_id, provider, provider_ref, reference, status, amount_cents, fee_cents,
		                                 currency, buyer_agreed, seller_agreed, synced_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), $11)`,
		e.DealID, e.Provider, e.ProviderRef, e.Reference, e.Status, e.AmountCents, e.FeeCents, e.Currency,
		e.BuyerAgreed, e.SellerAgreed, createdBy)
	return translate(err)
}

// UpdateEscrow stores the provider's latest state.
func UpdateEscrow(ctx context.Context, db DBTX, id uuid.UUID, status string, buyerAgreed, sellerAgreed bool) error {
	_, err := db.Exec(ctx, `
		UPDATE escrow_transactions
		SET status = $2, buyer_agreed = $3, seller_agreed = $4, synced_at = now(), updated_at = now()
		WHERE id = $1`, id, status, buyerAgreed, sellerAgreed)
	return err
}

// SetEscrowFee records the success fee Escrow.com really collected.
func SetEscrowFee(ctx context.Context, db DBTX, id uuid.UUID, feeCents int64) error {
	_, err := db.Exec(ctx, `UPDATE escrow_transactions SET fee_cents = $2 WHERE id = $1`, id, feeCents)
	return err
}

// collectedFeeSQL is the success fee Escrow.com collects on deal d: what the
// transaction carries, else what it would have on the part paid at closing. The
// row can still say pending while a sale completes: Escrow.com may report the
// payment and the release in one sync.
const collectedFeeSQL = `COALESCE(
	(SELECT ef.fee_cents FROM escrow_transactions ef
	  WHERE ef.deal_id = d.id AND ef.status <> 'cancelled' ORDER BY ef.created_at DESC LIMIT 1),
	ROUND(COALESCE(d.upfront_cents, d.amount_cents)::numeric * d.fee_bps / 10000)::bigint)`

// DeferEscrowSync sends a transaction that couldn't be synced to the back of
// the queue, so failing ones never keep the rest from being read.
func DeferEscrowSync(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE escrow_transactions SET synced_at = now() WHERE id = $1`, id)
	return err
}

// DealPartyEmails returns the buyer's and seller's account emails. Only the
// escrow provider sees them; they are never returned to the other party.
func DealPartyEmails(ctx context.Context, db DBTX, dealID uuid.UUID) (buyer, seller string, err error) {
	err = db.QueryRow(ctx, `
		SELECT b.email, s.email FROM deals d
		JOIN users b ON b.id = d.buyer_id JOIN users s ON s.id = d.seller_id
		WHERE d.id = $1`, dealID).Scan(&buyer, &seller)
	return buyer, seller, translate(err)
}
