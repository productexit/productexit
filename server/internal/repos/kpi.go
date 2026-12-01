package repos

import (
	"context"
	"time"
)

// KPICount is a count for one status.
type KPICount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// KPIMoney is a per-currency total. Amounts are never summed across currencies.
type KPIMoney struct {
	Currency    string `json:"currency"`
	Count       int    `json:"count"`
	AmountCents int64  `json:"amountCents"`
}

// KPIFeeGroup is a group of completed deals with the same price and fee rate,
// so the caller can round the fee per deal exactly as the deal does.
type KPIFeeGroup struct {
	Currency    string
	AmountCents int64
	FeeBps      int
	Count       int
}

// KPIUsers holds signup counts.
type KPIUsers struct {
	Signups  int `json:"signups"`
	Total    int `json:"total"`
	Verified int `json:"verified"`
}

// KPIOutbox is the email outbox's health.
type KPIOutbox struct {
	Failed               int  `json:"failed"`
	Pending              int  `json:"pending"`
	OldestPendingSeconds *int `json:"oldestPendingSeconds"`
}

// KPIUserCounts counts signups since a time and all active accounts.
func KPIUserCounts(ctx context.Context, db DBTX, since time.Time) (KPIUsers, error) {
	var u KPIUsers
	err := db.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE created_at >= $1)::int,
       count(*)::int,
       count(*) FILTER (WHERE email_verified_at IS NOT NULL)::int
FROM users`, since).Scan(&u.Signups, &u.Total, &u.Verified)
	return u, err
}

func kpiStatusCounts(ctx context.Context, db DBTX, query string) ([]KPICount, error) {
	rows, err := db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KPICount{}
	for rows.Next() {
		var c KPICount
		if err := rows.Scan(&c.Status, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// KPIListingsByStatus counts listings per status.
func KPIListingsByStatus(ctx context.Context, db DBTX) ([]KPICount, error) {
	return kpiStatusCounts(ctx, db, `SELECT status, count(*)::int FROM listings GROUP BY status ORDER BY status`)
}

// KPIDealsByStatus counts deals per current stage.
func KPIDealsByStatus(ctx context.Context, db DBTX) ([]KPICount, error) {
	return kpiStatusCounts(ctx, db, `SELECT status, count(*)::int FROM deals GROUP BY status ORDER BY status`)
}

func kpiMoney(ctx context.Context, db DBTX, query string, since time.Time) ([]KPIMoney, error) {
	rows, err := db.Query(ctx, query, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KPIMoney{}
	for rows.Next() {
		var m KPIMoney
		if err := rows.Scan(&m.Currency, &m.Count, &m.AmountCents); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// KPIGMV totals deals completed since a time, per currency.
func KPIGMV(ctx context.Context, db DBTX, since time.Time) ([]KPIMoney, error) {
	return kpiMoney(ctx, db, `
SELECT upper(currency), count(*)::int, COALESCE(sum(amount_cents), 0)::bigint
FROM deals WHERE status = 'completed' AND completed_at >= $1
GROUP BY upper(currency) ORDER BY 1`, since)
}

// KPIEscrowSecured totals Escrow.com transactions secured since a time
// (the deal's funded_at), per currency, excluding ones that never funded.
func KPIEscrowSecured(ctx context.Context, db DBTX, since time.Time) ([]KPIMoney, error) {
	return kpiMoney(ctx, db, `
SELECT upper(e.currency), count(*)::int, COALESCE(sum(e.amount_cents), 0)::bigint
FROM escrow_transactions e JOIN deals d ON d.id = e.deal_id
WHERE e.status IN ('funded', 'released', 'refunded') AND d.funded_at >= $1
GROUP BY upper(e.currency) ORDER BY 1`, since)
}

// KPIBillingPaid totals billing purchases paid since a time, per currency.
func KPIBillingPaid(ctx context.Context, db DBTX, since time.Time) ([]KPIMoney, error) {
	return kpiMoney(ctx, db, `
SELECT upper(currency), count(*)::int, COALESCE(sum(amount_cents), 0)::bigint
FROM billing_purchases WHERE status = 'paid' AND paid_at >= $1
GROUP BY upper(currency) ORDER BY 1`, since)
}

// KPIFeeGroups groups deals completed since a time by currency, price and fee rate.
func KPIFeeGroups(ctx context.Context, db DBTX, since time.Time) ([]KPIFeeGroup, error) {
	rows, err := db.Query(ctx, `
SELECT upper(currency), amount_cents, fee_bps, count(*)::int
FROM deals WHERE status = 'completed' AND completed_at >= $1
GROUP BY upper(currency), amount_cents, fee_bps`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []KPIFeeGroup
	for rows.Next() {
		var g KPIFeeGroup
		if err := rows.Scan(&g.Currency, &g.AmountCents, &g.FeeBps, &g.Count); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// KPIOutboxHealth reports failed and pending outbox rows and the age of the oldest pending one.
func KPIOutboxHealth(ctx context.Context, db DBTX) (KPIOutbox, error) {
	var o KPIOutbox
	err := db.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE status = 'failed')::int,
       count(*) FILTER (WHERE status = 'pending')::int,
       (extract(epoch FROM now() - min(created_at) FILTER (WHERE status = 'pending')))::int
FROM email_outbox`).Scan(&o.Failed, &o.Pending, &o.OldestPendingSeconds)
	return o, err
}
