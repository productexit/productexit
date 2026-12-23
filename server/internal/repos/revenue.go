package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/revenue"
	"github.com/productexit/productexit/server/internal/saasmetrics"
)

// SourceRow is a revenue connector link, with its encrypted token.
type SourceRow struct {
	ID             int64
	ProductID      uuid.UUID
	Kind           string
	ExternalRef    string
	TokenEnc       string
	LastSyncedAt   *time.Time
	DisconnectedAt *time.Time
	// ImportFrom is the first month this link may write. It is set when the
	// new owner connects after a sale, so the seller's months stay (F-19).
	ImportFrom *time.Time
}

const sourceColumns = `id, product_id, kind, external_ref, COALESCE(access_token_enc, ''), last_synced_at, disconnected_at, import_from`

func scanSource(row interface{ Scan(...any) error }) (SourceRow, error) {
	var s SourceRow
	err := row.Scan(&s.ID, &s.ProductID, &s.Kind, &s.ExternalRef, &s.TokenEnc, &s.LastSyncedAt, &s.DisconnectedAt, &s.ImportFrom)
	return s, translate(err)
}

// ConnectRevenueSource links a processor account to a product and schedules
// the first import at once. ErrConflict means another product already has that
// account connected. Reconnecting replaces the old link. On a product that
// changed hands the link imports from the month of the transfer only, so the
// months before the sale keep the seller's figures (F-19).
func ConnectRevenueSource(ctx context.Context, db DBTX, productID uuid.UUID, kind, accountRef, tokenEnc string) error {
	var importFrom *time.Time
	err := db.QueryRow(ctx, `
		INSERT INTO product_sources (product_id, kind, external_ref, access_token_enc, connected_at, last_synced_at,
		                             sync_status, sync_note, next_sync_at, disconnected_at, import_from, retired_at)
		VALUES ($1, $2, $3, $4, now(), NULL, 'idle', '', now(), NULL, `+importFromSQL+`, NULL)
		ON CONFLICT (product_id, kind) DO UPDATE SET
		    external_ref = EXCLUDED.external_ref, access_token_enc = EXCLUDED.access_token_enc,
		    connected_at = now(), last_synced_at = NULL, sync_status = 'idle', sync_note = '',
		    next_sync_at = now(), disconnected_at = NULL, import_from = EXCLUDED.import_from, retired_at = NULL
		RETURNING import_from`,
		productID, kind, accountRef, tokenEnc).Scan(&importFrom)
	if err != nil {
		return translate(err)
	}
	_, err = db.Exec(ctx, `UPDATE product_metrics SET source_disconnected_at = NULL
		WHERE product_id = $1 AND source = $2 AND ($3::date IS NULL OR period >= $3::date)`, productID, kind, importFrom)
	return err
}

// importFromSQL is the first month a new link on product $1 may write: the
// month of the last ownership transfer, or NULL for a product never sold.
const importFromSQL = `(SELECT date_trunc('month', ownership_transferred_at)::date FROM products
	WHERE id = $1 AND former_owner_id IS NOT NULL)`

// RevenueSource returns a product's connector link of the given kind (active or not).
func RevenueSource(ctx context.Context, db DBTX, productID uuid.UUID, kind string) (SourceRow, error) {
	return scanSource(db.QueryRow(ctx, `SELECT `+sourceColumns+` FROM product_sources WHERE product_id = $1 AND kind = $2`, productID, kind))
}

// LockSourceForImport locks a source and reports whether it is still connected
// with the key an import used. An import takes minutes, so call it before
// saving what one read: false means the seller disconnected or changed the key.
func LockSourceForImport(ctx context.Context, db DBTX, id int64, tokenEnc string) (bool, error) {
	var same bool
	err := db.QueryRow(ctx, `SELECT disconnected_at IS NULL AND COALESCE(access_token_enc, '') = $2
		FROM product_sources WHERE id = $1 FOR UPDATE`, id, tokenEnc).Scan(&same)
	if errors.Is(translate(err), ErrNotFound) {
		return false, nil
	}
	return same, err
}

// ActiveSourceByAccount finds the connected product for a processor account.
func ActiveSourceByAccount(ctx context.Context, db DBTX, kind, accountRef string) (SourceRow, error) {
	return scanSource(db.QueryRow(ctx, `
		SELECT `+sourceColumns+` FROM product_sources
		WHERE kind = $1 AND external_ref = $2 AND disconnected_at IS NULL`, kind, accountRef))
}

// ClaimDueSource leases one source whose sync is due. The lease keeps other
// instances off it for leaseFor even if this one crashes; SKIP LOCKED keeps
// two instances from claiming it at once.
func ClaimDueSource(ctx context.Context, db DBTX, leaseFor time.Duration) (SourceRow, bool, error) {
	s, err := scanSource(db.QueryRow(ctx, `
		UPDATE product_sources SET sync_status = 'syncing', next_sync_at = now() + make_interval(secs => $1)
		WHERE id = (
		    SELECT id FROM product_sources
		    WHERE disconnected_at IS NULL AND kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments')
		      AND access_token_enc IS NOT NULL AND (next_sync_at IS NULL OR next_sync_at <= now())
		      -- After a sale the seller's link imports only for an earnout (F-19).
		      AND NOT (`+sellerHeldSQL("product_sources")+` AND NOT `+earnoutPendingSQL("product_sources.product_id")+`)
		    ORDER BY next_sync_at NULLS FIRST LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+sourceColumns, leaseFor.Seconds()))
	if errors.Is(err, ErrNotFound) {
		return SourceRow{}, false, nil
	}
	return s, err == nil, err
}

// FinishSync records how an import ended. failure is empty on success; note is
// a non-fatal remark such as skipped currencies.
func FinishSync(ctx context.Context, db DBTX, id int64, failure, note string, next time.Time) error {
	status, msg := "idle", note
	if failure != "" {
		status, msg = "error", failure
	}
	_, err := db.Exec(ctx, `
		UPDATE product_sources SET sync_status = $2, sync_note = $3, next_sync_at = $4,
		       last_synced_at = CASE WHEN $2 = 'idle' THEN now() ELSE last_synced_at END
		WHERE id = $1`, id, status, msg, next)
	return err
}

// DisconnectRevenueSource ends a link: the token is wiped, past months stay
// stamped with when the feed stopped, the partial current month is dropped, and
// the revenue verification is withdrawn.
func DisconnectRevenueSource(ctx context.Context, db DBTX, productID uuid.UUID, kind string) error {
	if _, err := db.Exec(ctx, `
		UPDATE product_sources SET disconnected_at = now(), access_token_enc = NULL, sync_status = 'idle', sync_note = '', next_sync_at = NULL
		WHERE product_id = $1 AND kind = $2 AND disconnected_at IS NULL`, productID, kind); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `DELETE FROM product_metrics WHERE product_id = $1 AND source = $2 AND period >= date_trunc('month', now())::date`, productID, kind); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE product_metrics SET source_disconnected_at = now() WHERE product_id = $1 AND source = $2 AND source_disconnected_at IS NULL`, productID, kind); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE product_verifications SET status = 'failed', detail = $2 WHERE product_id = $1 AND kind = 'revenue'
		  AND NOT EXISTS (SELECT 1 FROM product_sources s WHERE s.product_id = $1 AND s.kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments')
		                  AND s.disconnected_at IS NULL)`, productID, kind+" disconnected")
	return err
}

// MonthlyCosts is the seller's stated costs, else the account inventory's total.
func MonthlyCosts(ctx context.Context, db DBTX, productID uuid.UUID) (*int64, error) {
	var costs *int64
	if err := db.QueryRow(ctx, `SELECT monthly_costs_cents FROM products WHERE id = $1`, productID).Scan(&costs); err != nil {
		return nil, translate(err)
	}
	if costs != nil {
		return costs, nil
	}
	services, err := ProductServices(ctx, db, productID)
	if err != nil {
		return nil, err
	}
	return SumServiceCosts(services), nil
}

// SaveConnectorMetrics upserts a connector's months, marks revenue verified
// and refreshes the derived summary. Months the connector did not report keep
// whatever rows they had, and so do months before from (nil: no floor).
func SaveConnectorMetrics(ctx context.Context, db DBTX, productID uuid.UUID, source string, months []revenue.MonthMetrics, from *time.Time) (time.Time, error) {
	var newest time.Time
	costs, err := MonthlyCosts(ctx, db, productID)
	if err != nil {
		return newest, err
	}
	for _, m := range months {
		if from != nil && m.Period.Before(*from) {
			continue
		}
		var profit *int64
		if costs != nil {
			p := m.RevenueCents - *costs
			profit = &p
		}
		var origCur *string
		var origMRR *int64
		if m.OriginalCurrency != "" {
			c, v := m.OriginalCurrency, m.OriginalMRRCents
			origCur, origMRR = &c, &v
		}
		tag, err := db.Exec(ctx, `
			INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents, paying_customers,
			    new_mrr_cents, expansion_mrr_cents, contraction_mrr_cents, churned_mrr_cents, reactivation_mrr_cents,
			    customers_start, customers_new, customers_churned, top_customer_share_bps, top10_customer_share_bps,
			    profit_cents, original_currency, original_mrr_cents, source_disconnected_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULL)
			ON CONFLICT (product_id, period, source) DO UPDATE SET
			    mrr_cents = EXCLUDED.mrr_cents, revenue_cents = EXCLUDED.revenue_cents, paying_customers = EXCLUDED.paying_customers,
			    new_mrr_cents = EXCLUDED.new_mrr_cents, expansion_mrr_cents = EXCLUDED.expansion_mrr_cents,
			    contraction_mrr_cents = EXCLUDED.contraction_mrr_cents, churned_mrr_cents = EXCLUDED.churned_mrr_cents,
			    reactivation_mrr_cents = EXCLUDED.reactivation_mrr_cents, customers_start = EXCLUDED.customers_start,
			    customers_new = EXCLUDED.customers_new, customers_churned = EXCLUDED.customers_churned,
			    top_customer_share_bps = EXCLUDED.top_customer_share_bps, top10_customer_share_bps = EXCLUDED.top10_customer_share_bps,
			    profit_cents = EXCLUDED.profit_cents, original_currency = EXCLUDED.original_currency,
			    original_mrr_cents = EXCLUDED.original_mrr_cents, source_disconnected_at = NULL
			WHERE (product_metrics.mrr_cents, product_metrics.revenue_cents, product_metrics.paying_customers,
			    product_metrics.new_mrr_cents, product_metrics.expansion_mrr_cents, product_metrics.contraction_mrr_cents,
			    product_metrics.churned_mrr_cents, product_metrics.reactivation_mrr_cents, product_metrics.customers_start,
			    product_metrics.customers_new, product_metrics.customers_churned, product_metrics.top_customer_share_bps,
			    product_metrics.top10_customer_share_bps, product_metrics.profit_cents, product_metrics.original_currency,
			    product_metrics.original_mrr_cents, product_metrics.source_disconnected_at)
			  IS DISTINCT FROM (EXCLUDED.mrr_cents, EXCLUDED.revenue_cents, EXCLUDED.paying_customers,
			    EXCLUDED.new_mrr_cents, EXCLUDED.expansion_mrr_cents, EXCLUDED.contraction_mrr_cents,
			    EXCLUDED.churned_mrr_cents, EXCLUDED.reactivation_mrr_cents, EXCLUDED.customers_start,
			    EXCLUDED.customers_new, EXCLUDED.customers_churned, EXCLUDED.top_customer_share_bps,
			    EXCLUDED.top10_customer_share_bps, EXCLUDED.profit_cents, EXCLUDED.original_currency,
			    EXCLUDED.original_mrr_cents, NULL::timestamptz)`,
			productID, m.Period, source, m.MRRCents, m.RevenueCents, m.PayingCustomers,
			m.NewMRRCents, m.ExpansionMRRCents, m.ContractionMRRCents, m.ChurnedMRRCents, m.ReactivationMRRCents,
			m.CustomersStart, m.CustomersNew, m.CustomersChurned, m.TopCustomerShareBps, m.Top10CustomerShareBps,
			profit, origCur, origMRR)
		if err != nil {
			return newest, err
		}
		if tag.RowsAffected() == 1 && m.Period.After(newest) {
			newest = m.Period
		}
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO product_verifications (product_id, kind, status, detail, verified_at)
		VALUES ($1, 'revenue', 'passed', $2, now())
		ON CONFLICT (product_id, kind) DO UPDATE SET status = 'passed', detail = EXCLUDED.detail, verified_at = now()`,
		productID, source); err != nil {
		return newest, err
	}
	return newest, RefreshMetricSummary(ctx, db, productID)
}

// WatchableListingForProduct is the product's live listing (published or under
// offer), the one people watch. ErrNotFound when there is none.
func WatchableListingForProduct(ctx context.Context, db DBTX, productID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM listings WHERE product_id = $1 AND status IN ('published', 'under_offer')
		ORDER BY created_at DESC LIMIT 1`, productID).Scan(&id)
	return id, translate(err)
}

// FinancialsHiddenFor is true when product's NDA hides financials from userID.
func FinancialsHiddenFor(ctx context.Context, db DBTX, listingID, userID uuid.UUID) (bool, error) {
	var hidden bool
	err := db.QueryRow(ctx, `SELECT `+ndaHidesSQL(models.NDASectionFinancials)+` AND NOT `+ndaUnlockedSQL("$2")+`
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID, userID).Scan(&hidden)
	return hidden, translate(err)
}

// MetricSeries loads a product's last 24 months, connector rows preferred over
// self-reported ones for the same month, oldest first. before leaves out that
// month and later ones; the zero time keeps them all.
func MetricSeries(ctx context.Context, db DBTX, productID uuid.UUID, before time.Time) (saasmetrics.Input, error) {
	var in saasmetrics.Input
	rows, err := db.Query(ctx, `
		SELECT period, source <> 'self_reported', mrr_cents, revenue_cents, paying_customers, trailing_revenue_cents,
		       new_mrr_cents, expansion_mrr_cents, contraction_mrr_cents, churned_mrr_cents, reactivation_mrr_cents,
		       customers_start, customers_new, customers_churned, top_customer_share_bps, top10_customer_share_bps,
		       marketing_spend_cents, churn_bps, nrr_bps
		FROM (
		    SELECT DISTINCT ON (period) *
		    FROM product_metrics WHERE product_id = $1 AND ($2::date IS NULL OR period < $2)
		    ORDER BY period DESC, (source = 'self_reported'), NOT `+ownerConnectorSQL("product_metrics")+`, id DESC
		) m ORDER BY period DESC LIMIT 24`, productID, pgtype.Date{Time: before, Valid: !before.IsZero()})
	if err != nil {
		return in, err
	}
	defer rows.Close()
	for rows.Next() {
		var m saasmetrics.Month
		if err := rows.Scan(&m.Period, &m.Connector, &m.MRRCents, &m.RevenueCents, &m.PayingCustomers, &m.TrailingRevenueCents,
			&m.NewMRRCents, &m.ExpansionMRRCents, &m.ContractionMRRCents, &m.ChurnedMRRCents, &m.ReactivationMRRCents,
			&m.CustomersStart, &m.CustomersNew, &m.CustomersChurned, &m.TopCustomerShareBps, &m.Top10ShareBps,
			&m.MarketingSpendCents, &m.ChurnBps, &m.NRRBps); err != nil {
			return in, err
		}
		in.Months = append(in.Months, m)
	}
	if err := rows.Err(); err != nil {
		return in, err
	}
	for i, j := 0, len(in.Months)-1; i < j; i, j = i+1, j-1 {
		in.Months[i], in.Months[j] = in.Months[j], in.Months[i]
	}
	in.MonthlyCostsCents, err = MonthlyCosts(ctx, db, productID)
	return in, err
}

// SaaSMetricsFor derives a product's metric panel.
func SaaSMetricsFor(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.SaaSMetric, error) {
	in, err := MetricSeries(ctx, db, productID, time.Time{})
	if err != nil {
		return nil, err
	}
	return ToModelMetrics(saasmetrics.Derive(in)), nil
}

// ToModelMetrics converts derived values for the API.
func ToModelMetrics(vs []saasmetrics.Value) []models.SaaSMetric {
	out := make([]models.SaaSMetric, 0, len(vs))
	for _, v := range vs {
		out = append(out, models.SaaSMetric{Key: v.Key, Unit: v.Unit, Value: v.Value, Source: v.Source, NA: v.NA})
	}
	return out
}

// RefreshMetricSummary recomputes the columns marketplace filters read.
func RefreshMetricSummary(ctx context.Context, db DBTX, productID uuid.UUID) error {
	in, err := MetricSeries(ctx, db, productID, time.Time{})
	if err != nil {
		return err
	}
	s := saasmetrics.Summarize(in)
	_, err = db.Exec(ctx, `
		INSERT INTO product_metric_summary (product_id, gross_churn_bps, nrr_bps, growth_bps, margin_bps, annual_profit_cents, verified, computed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (product_id) DO UPDATE SET gross_churn_bps = EXCLUDED.gross_churn_bps, nrr_bps = EXCLUDED.nrr_bps,
		    growth_bps = EXCLUDED.growth_bps, margin_bps = EXCLUDED.margin_bps,
		    annual_profit_cents = EXCLUDED.annual_profit_cents, verified = EXCLUDED.verified, computed_at = now()`,
		productID, s.GrossChurnBps, s.NRRBps, s.GrowthBps, s.MarginBps, s.AnnualProfitCents, s.Verified)
	return err
}

// ProductsMissingSummary lists products that have metrics but no summary yet.
func ProductsMissingSummary(ctx context.Context, db DBTX, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT DISTINCT m.product_id FROM product_metrics m
		WHERE NOT EXISTS (SELECT 1 FROM product_metric_summary s WHERE s.product_id = m.product_id) LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ProductSold reports whether the product has a sold listing.
func ProductSold(ctx context.Context, db DBTX, productID uuid.UUID) (bool, error) {
	var sold bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM listings WHERE product_id = $1 AND status = 'sold')`, productID).Scan(&sold)
	return sold, err
}
