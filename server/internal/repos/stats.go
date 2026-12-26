package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ProductStats returns the numbers in a product's stats boxes as buyers see
// them: connector data first, then the seller's own entries.
func ProductStats(ctx context.Context, db DBTX, productID uuid.UUID, formerOwner bool) (models.ProductStats, error) {
	var st models.ProductStats
	m, err := listingMetrics(ctx, db, productID, formerOwner)
	if err != nil {
		return st, err
	}
	st.MRRCents, st.TrailingRevenueCents, st.PayingCustomers = m.MRRCents, m.TrailingRevenueCents, m.PayingCustomers
	st.ChurnBps, st.NRRBps = m.ChurnBps, m.NRRBps
	st.RevenueFromConnector = m.RevenueSource != "" && m.RevenueSource != "self_reported"

	var startedOn time.Time
	var costs *int64
	if err := db.QueryRow(ctx, `SELECT started_on, monthly_costs_cents FROM products WHERE id = $1`, productID).
		Scan(&startedOn, &costs); err != nil {
		return st, translate(err)
	}
	st.StartedOn = startedOn.Format("2006-01-02")
	if costs == nil {
		services, err := ProductServices(ctx, db, productID)
		if err != nil {
			return st, err
		}
		costs = SumServiceCosts(services)
	}
	st.MonthlyCostsCents = costs
	if st.Traction, err = TractionSignals(ctx, db, productID); err != nil {
		return st, err
	}
	if formerOwner {
		return st, nil // the rest is about the current month
	}
	return st, loadSelfReportedExtras(ctx, db, productID, &st)
}

// discrepancyBps is the gap, in basis points of the connector's figure, that
// makes the seller's own MRR a warning.
const discrepancyBps = 1000

// loadSelfReportedExtras fills the seller's optional extras and compares their
// current-month MRR with a connector's.
func loadSelfReportedExtras(ctx context.Context, db DBTX, productID uuid.UUID, st *models.ProductStats) error {
	var selfMRR, connMRR *int64
	err := db.QueryRow(ctx, `
		SELECT churned_mrr_cents, customers_new, marketing_spend_cents, mrr_cents
		FROM product_metrics
		WHERE product_id = $1 AND source = 'self_reported' AND period = date_trunc('month', current_date)::date`, productID).
		Scan(&st.ChurnedMRRCents, &st.NewCustomers, &st.MarketingSpendCents, &selfMRR)
	if err := translate(err); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	err = db.QueryRow(ctx, `
		SELECT mrr_cents FROM product_metrics
		WHERE product_id = $1 AND source <> 'self_reported' AND source_disconnected_at IS NULL
		ORDER BY period DESC LIMIT 1`, productID).Scan(&connMRR)
	if err := translate(err); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if selfMRR != nil && connMRR != nil && *connMRR > 0 {
		diff := *selfMRR - *connMRR
		if diff < 0 {
			diff = -diff
		}
		if bps := int(diff * 10000 / *connMRR); bps > discrepancyBps {
			st.Discrepancy = &models.RevenueDiscrepancy{SelfReportedMRRCents: *selfMRR, ConnectorMRRCents: *connMRR, DiffBps: bps}
		}
	}
	return nil
}

// StatsWrite is a full replacement of the seller-entered stats.
type StatsWrite struct {
	MRRCents             *int64
	TrailingRevenueCents *int64
	PayingCustomers      *int
	ChurnBps             *int
	NRRBps               *int
	ChurnedMRRCents      *int64
	NewCustomers         *int
	MarketingSpendCents  *int64
	MonthlyCostsCents    *int64 // nil means "use the account inventory's total"
	StartedOn            *time.Time
	Traction             []models.TractionSignal
}

// SaveProductStats stores the seller's stats. Revenue numbers go in a
// self-reported row for the current month, so a connected source still wins
// for that month. Clearing every revenue field removes the row.
func SaveProductStats(ctx context.Context, db DBTX, productID uuid.UUID, w StatsWrite) error {
	if _, err := db.Exec(ctx, `
		UPDATE products SET monthly_costs_cents = $2, started_on = COALESCE($3, started_on), updated_at = now()
		WHERE id = $1`, productID, w.MonthlyCostsCents, w.StartedOn); err != nil {
		return err
	}

	noRevenue := w.MRRCents == nil && w.TrailingRevenueCents == nil && w.PayingCustomers == nil &&
		w.ChurnBps == nil && w.NRRBps == nil && w.ChurnedMRRCents == nil && w.NewCustomers == nil && w.MarketingSpendCents == nil
	if noRevenue {
		if _, err := db.Exec(ctx, `DELETE FROM product_metrics
			WHERE product_id = $1 AND source = 'self_reported' AND period = date_trunc('month', current_date)::date`,
			productID); err != nil {
			return err
		}
	} else {
		if _, err := db.Exec(ctx, `
			INSERT INTO product_metrics (product_id, period, mrr_cents, paying_customers, source,
			                             churn_bps, nrr_bps, trailing_revenue_cents,
			                             churned_mrr_cents, customers_new, marketing_spend_cents)
			VALUES ($1, date_trunc('month', current_date)::date, COALESCE($2, 0), COALESCE($3, 0), 'self_reported', $4, $5, $6, $7, $8, $9)
			ON CONFLICT (product_id, period, source) DO UPDATE SET
			    mrr_cents = EXCLUDED.mrr_cents, paying_customers = EXCLUDED.paying_customers,
			    churn_bps = EXCLUDED.churn_bps, nrr_bps = EXCLUDED.nrr_bps,
			    trailing_revenue_cents = EXCLUDED.trailing_revenue_cents,
			    churned_mrr_cents = EXCLUDED.churned_mrr_cents, customers_new = EXCLUDED.customers_new,
			    marketing_spend_cents = EXCLUDED.marketing_spend_cents`,
			productID, w.MRRCents, w.PayingCustomers, w.ChurnBps, w.NRRBps, w.TrailingRevenueCents,
			w.ChurnedMRRCents, w.NewCustomers, w.MarketingSpendCents); err != nil {
			return err
		}
	}

	if _, err := db.Exec(ctx, `DELETE FROM traction_signals WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for i, t := range w.Traction {
		if _, err := db.Exec(ctx,
			`INSERT INTO traction_signals (product_id, label, value, position) VALUES ($1, $2, $3, $4)`,
			productID, t.Label, t.Value, i); err != nil {
			return err
		}
	}
	return RefreshMetricSummary(ctx, db, productID)
}

// ProductLogo returns a product's stored logo file name (empty = none).
func ProductLogo(ctx context.Context, db DBTX, productID uuid.UUID) (string, error) {
	var file string
	err := db.QueryRow(ctx, `SELECT logo_file FROM products WHERE id = $1`, productID).Scan(&file)
	return file, translate(err)
}

// SetProductLogo records (or, with an empty name, clears) the logo file.
func SetProductLogo(ctx context.Context, db DBTX, productID uuid.UUID, file string) error {
	_, err := db.Exec(ctx, `UPDATE products SET logo_file = $2, updated_at = now() WHERE id = $1`, productID, file)
	return err
}
