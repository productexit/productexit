package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/saasmetrics"
)

// seedMetricListing publishes a product with 12 months of connector-style rows.
func seedMetricListing(t *testing.T, pool *pgxpool.Pool, studio *StudioService, owner uuid.UUID, name string, churned, costs int64, hide bool) (product, listing uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	product = newPostRevenueProduct(t, pool, studio, owner, name)
	exec(t, pool, `UPDATE products SET monthly_costs_cents = $2, started_on = current_date - interval '3 years' WHERE id = $1`, product, costs)
	exec(t, pool, `
		INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents, paying_customers,
		    churned_mrr_cents, contraction_mrr_cents, expansion_mrr_cents, customers_start, customers_churned, customers_new,
		    top_customer_share_bps, top10_customer_share_bps)
		SELECT $1, (date_trunc('month', current_date) - make_interval(months => g))::date, 'stripe', 10000, 10000, 50,
		       $2, 0, 0, 50, 1, 2, 1200, 5000
		FROM generate_series(0, 11) g`, product, churned)
	if err := repos.RefreshMetricSummary(ctx, pool, product); err != nil {
		t.Fatal(err)
	}
	if hide {
		exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['financials'] WHERE id = $1`, product)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, sale_reason, published_at)
		VALUES ($1, 'published', 500000, 'Moving on', now()) RETURNING id`, product).Scan(&listing); err != nil {
		t.Fatal(err)
	}
	return product, listing
}

func TestMetricFiltersSortAndNDA(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	listings := NewListingService(pool)
	seller := newUser(t, pool, "Metrics")
	cleanupUsers(t, pool, seller)

	_, low := seedMetricListing(t, pool, studio, seller, "LowChurn", 100, 2000, false)
	_, high := seedMetricListing(t, pool, studio, seller, "HighChurn", 600, 1000, false)
	_, hidden := seedMetricListing(t, pool, studio, seller, "HiddenFinancials", 50, 500, true)
	ids := []uuid.UUID{low, high, hidden}

	search := func(mutate func(*repos.ListingFilter)) []uuid.UUID {
		t.Helper()
		f := repos.ListingFilter{IDs: ids}
		mutate(&f)
		page, err := listings.Search(ctx, f, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []uuid.UUID
		for _, l := range page.Listings {
			out = append(out, l.ID)
		}
		return out
	}
	bps := func(n int) *int { return &n }

	// Churn below 3% matches only the low-churn listing; the NDA-hidden one is left out.
	if got := search(func(f *repos.ListingFilter) { f.MaxChurnBps = bps(300) }); len(got) != 1 || got[0] != low {
		t.Fatalf("max churn = %v", got)
	}
	// Twelve months of flat MRR is 0% growth: it matches "growth above -1%" but not "above 5%".
	if got := search(func(f *repos.ListingFilter) { f.MinGrowthBps = bps(-100) }); len(got) != 2 {
		t.Fatalf("min growth -1%% = %v", got)
	}
	if got := search(func(f *repos.ListingFilter) { f.MinGrowthBps = bps(500) }); len(got) != 0 {
		t.Fatalf("min growth 5%% = %v", got)
	}
	// Margins: low 80%, high 90%, and the hidden listing's real 95% never matches.
	if got := search(func(f *repos.ListingFilter) { f.MinMarginBps = bps(9500) }); len(got) != 0 {
		t.Fatalf("margin 95%% = %v", got)
	}
	if got := search(func(f *repos.ListingFilter) { f.MinMarginBps = bps(8500) }); len(got) != 1 || got[0] != high {
		t.Fatalf("min margin = %v", got)
	}
	if got := search(func(f *repos.ListingFilter) { f.RevenueVerified = true }); len(got) != 0 {
		// Seeded rows carry no revenue verification, so the verified toggle excludes them.
		t.Fatalf("verified = %v", got)
	}

	// Profit sort: High ($1,080) before Low ($960) and the hidden one last, though its real profit is highest.
	got := search(func(f *repos.ListingFilter) { f.Sort = repos.SortProfitDesc })
	if len(got) != 3 || got[0] != high || got[1] != low || got[2] != hidden {
		t.Fatalf("profit sort = %v (want %v)", got, []uuid.UUID{high, low, hidden})
	}
	if _, err := listings.Search(ctx, repos.ListingFilter{IDs: ids, MaxChurnBps: bps(-1)}, nil); err == nil {
		t.Fatal("negative churn accepted")
	}

	// The listing page: derived metrics for the open listing, nothing for the NDA-hidden one.
	d, err := listings.Detail(ctx, low, nil)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]models.SaaSMetric{}
	for _, m := range d.SaaSMetrics {
		byKey[m.Key] = m
	}
	if byKey[saasmetrics.KeyGrossChurn].Value != 100 || byKey[saasmetrics.KeyGrossChurn].Source != "verified" {
		t.Fatalf("gross churn = %+v", byKey[saasmetrics.KeyGrossChurn])
	}
	if byKey[saasmetrics.KeyARPU].Value != 200 || byKey[saasmetrics.KeyTopCustomer].Value != 1200 {
		t.Fatalf("arpu/top = %+v %+v", byKey[saasmetrics.KeyARPU], byKey[saasmetrics.KeyTopCustomer])
	}
	if !d.MRRHistory[len(d.MRRHistory)-1].Verified || d.MRRHistory[len(d.MRRHistory)-1].ChurnedMRRCents == nil {
		t.Fatalf("mrr history point = %+v", d.MRRHistory[len(d.MRRHistory)-1])
	}
	hd, err := listings.Detail(ctx, hidden, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(hd.SaaSMetrics) != 0 || len(hd.MRRHistory) != 0 || hd.Metrics.MRRCents != nil {
		t.Fatalf("NDA-hidden financials leaked: %+v %+v", hd.SaaSMetrics, hd.MRRHistory)
	}
}

// Saving the account inventory changes costs, so margin filters must follow it.
func TestMetricSummaryFollowsInventoryCosts(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	listings := NewListingService(pool)
	seller := newUser(t, pool, "InventoryCosts")
	cleanupUsers(t, pool, seller)

	product, listing := seedMetricListing(t, pool, studio, seller, "InventoryCosts", 100, 2000, false)
	// No stated costs: the inventory total is the only source.
	exec(t, pool, `UPDATE products SET monthly_costs_cents = NULL WHERE id = $1`, product)
	if err := repos.RefreshMetricSummary(ctx, pool, product); err != nil {
		t.Fatal(err)
	}
	matches := func(minMarginBps int) bool {
		t.Helper()
		page, err := listings.Search(ctx, repos.ListingFilter{IDs: []uuid.UUID{listing}, MinMarginBps: &minMarginBps}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Listings) == 1
	}
	save := func(cost int64) {
		t.Helper()
		svc := []models.ProductService{{Layer: "hosting", Service: "Cloud", MonthlyCostCents: &cost}}
		if _, err := studio.ReplaceServices(ctx, seller, product, svc, false); err != nil {
			t.Fatal(err)
		}
	}

	if matches(8500) {
		t.Fatal("no costs known yet, margin must not match")
	}
	save(1000) // MRR 10000: margin 90%
	if !matches(8500) {
		t.Fatal("margin filter did not pick up the saved inventory costs")
	}
	save(4000) // margin 60%
	if matches(8500) {
		t.Fatal("margin filter still uses the old inventory costs")
	}
}

func TestSelfReportedExtrasAndDiscrepancy(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Self")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "SelfReported")

	mrr, customers, churned, newC, spend := int64(100000), 40, int64(2000), 5, int64(50000)
	p, err := studio.UpdateStats(ctx, seller, product, UpdateStatsInput{
		MRRCents: &mrr, PayingCustomers: &customers, ChurnedMRRCents: &churned, NewCustomers: &newC, MarketingSpendCents: &spend,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Stats.ChurnedMRRCents == nil || *p.Stats.ChurnedMRRCents != churned || *p.Stats.NewCustomers != 5 || *p.Stats.MarketingSpendCents != spend {
		t.Fatalf("stats = %+v", p.Stats)
	}
	if p.Stats.Discrepancy != nil {
		t.Fatal("no connector yet, so no discrepancy")
	}
	bad := int64(-1)
	if _, err := studio.UpdateStats(ctx, seller, product, UpdateStatsInput{MRRCents: &mrr, MarketingSpendCents: &bad}); err == nil {
		t.Fatal("negative marketing spend accepted")
	}

	// A connector figure 20% below the seller's own raises the warning, and the
	// connector figure is what buyers see.
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, paying_customers)
		VALUES ($1, date_trunc('month', current_date)::date, 'stripe', 80000, 38)`, product)
	p, err = studio.Product(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	d := p.Stats.Discrepancy
	if d == nil || d.SelfReportedMRRCents != 100000 || d.ConnectorMRRCents != 80000 || d.DiffBps != 2500 {
		t.Fatalf("discrepancy = %+v", d)
	}
	if p.Stats.MRRCents == nil || *p.Stats.MRRCents != 80000 || !p.Stats.RevenueFromConnector {
		t.Fatalf("stats MRR = %v", p.Stats.MRRCents)
	}
	// Within 10% there is no warning.
	exec(t, pool, `UPDATE product_metrics SET mrr_cents = 95000 WHERE product_id = $1 AND source = 'stripe'`, product)
	if p, _ = studio.Product(ctx, seller, product); p.Stats.Discrepancy != nil {
		t.Fatalf("5%% gap flagged: %+v", p.Stats.Discrepancy)
	}
}

func TestSoldListingPromptsDisconnect(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "SoldOut")
	tok := strings.Repeat("x", 8)
	exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref, access_token_enc) VALUES ($1, 'stripe', $2, $3)`,
		product, "acct_"+uuid.NewString()[:8], tok)
	p, _ := studio.Product(ctx, seller, product)
	if len(p.Sources) == 0 || p.Sources[0].PromptDisconnect {
		t.Fatalf("not sold yet: %+v", p.Sources)
	}
	exec(t, pool, `INSERT INTO listings (product_id, status, asking_price_cents, sale_reason, published_at) VALUES ($1, 'sold', 100000, 'x', now())`, product)
	p, _ = studio.Product(ctx, seller, product)
	if !p.Sources[0].PromptDisconnect {
		t.Fatal("seller should be prompted to disconnect after the sale")
	}
}

func TestListingMRRCaveatsFollowSources(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	listings := NewListingService(pool)
	seller := newUser(t, pool, "Caveats")
	cleanupUsers(t, pool, seller)

	// Stripe-backed with a sync note, and one Paddle month.
	p1, l1 := seedMetricListing(t, pool, studio, seller, "CaveatStripe", 100, 1000, false)
	exec(t, pool, `
		INSERT INTO product_sources (product_id, kind, external_ref, sync_status, sync_note)
		VALUES ($1, 'stripe', 'acct_caveat_test', 'idle', 'Skipped EUR: no rate')`, p1)
	exec(t, pool, `
		INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents)
		VALUES ($1, (date_trunc('month', current_date) - interval '20 months')::date, 'paddle', 500, 500)`, p1)
	endEarlyAccess(t, pool, l1)
	d, err := listings.Detail(ctx, l1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.MRRCaveats) != 2 || d.MRRCaveats[0].Source != "stripe" || d.MRRCaveats[1].Source != "paddle" {
		t.Fatalf("caveats = %+v, want stripe then paddle", d.MRRCaveats)
	}
	if d.MRRCaveats[0].Note != "Skipped EUR: no rate" || d.MRRCaveats[0].Codes[0] != models.MRRCaveatCurrentSubscriptions ||
		d.MRRCaveats[1].Codes[0] != models.MRRCaveatDiscountsNotApplied || d.MRRCaveats[1].Note != "" {
		t.Fatalf("unexpected caveat contents: %+v", d.MRRCaveats)
	}

	// Self-reported only: nothing.
	p2, l2 := seedMetricListing(t, pool, studio, seller, "CaveatSelf", 100, 1000, false)
	exec(t, pool, `UPDATE product_metrics SET source = 'self_reported' WHERE product_id = $1`, p2)
	endEarlyAccess(t, pool, l2)
	d, err = listings.Detail(ctx, l2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.MRRCaveats == nil || len(d.MRRCaveats) != 0 {
		t.Fatalf("self-reported listing caveats = %+v, want empty", d.MRRCaveats)
	}

	// Masked financials: caveats masked too.
	p3, l3 := seedMetricListing(t, pool, studio, seller, "CaveatHidden", 100, 1000, true)
	_ = p3
	endEarlyAccess(t, pool, l3)
	d, err = listings.Detail(ctx, l3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.MRRCaveats == nil || len(d.MRRCaveats) != 0 {
		t.Fatalf("masked listing caveats = %+v, want empty", d.MRRCaveats)
	}
}
