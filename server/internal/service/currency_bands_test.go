package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// A profile's deal volume adds currencies up in US dollars.
func TestVolumeBandConvertsCurrencies(t *testing.T) {
	pool := useTestRates(t)
	ctx := context.Background()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	for currency, cents := range map[string]int64{"CAD": 6_000_000, "USD": 600_000} { // $43,200 + $6,000
		id := dealAwaitingFunding(t, pool, seller, buyer, cents, currency)
		exec(t, pool, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, id)
	}
	track, err := repos.UserTrackRecord(ctx, pool, seller)
	if err != nil {
		t.Fatal(err)
	}
	if track.VolumeBand != "$10k–$50k" {
		t.Fatalf("volume band = %q", track.VolumeBand)
	}
}

// The pricing tip, also the weekly email's, quotes the listing's own currency.
func TestPriceTipUsesTheListingCurrency(t *testing.T) {
	pool, ctx := newTestPool(t), context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	listing := publishedListing(t, pool, seller, "published")
	setCurrency(t, pool, listing, "AUD")
	var product uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, source)
		VALUES ($1, date_trunc('month', now())::date, 10000, 'self_reported')`, product)
	facts, err := repos.ListingTipFacts(ctx, pool, listing, product)
	if err != nil {
		t.Fatal(err)
	}
	tips, err := NewAnalyticsService(pool, slog.New(slog.DiscardHandler), "secret", "https://productexit.test").tips(ctx, product, facts)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(tips, func(tip models.AnalyticsTip) bool { return tip.Key == "price_above_valuation" })
	if i < 0 || !strings.Contains(tips[i].Detail, "up to about AUD ") || strings.Contains(tips[i].Detail, "$") {
		t.Fatalf("tips = %+v", tips)
	}
}
