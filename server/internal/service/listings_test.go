package service

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/migrations"
)

func TestNormalizeListingFilterDefaults(t *testing.T) {
	f, err := NormalizeListingFilter(repos.ListingFilter{
		Query:      "  ship  ",
		Categories: []string{"finance", "finance"},
		TechStack:  []string{" Go ", "Go", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Query != "ship" || f.Sort != repos.SortNewest || f.Limit != DefaultListingPageSize || f.Offset != 0 {
		t.Fatalf("defaults not applied: %+v", f)
	}
	if len(f.Categories) != 1 || len(f.TechStack) != 1 || f.TechStack[0] != "Go" {
		t.Fatalf("not de-duplicated: %+v", f)
	}
}

func TestNormalizeListingFilterRejects(t *testing.T) {
	cases := map[string]repos.ListingFilter{
		"category":   {Categories: []string{"crypto"}},
		"billing":    {BillingModels: []string{"lifetime"}},
		"stage":      {Stage: "idea"},
		"sort":       {Sort: "random"},
		"min > max":  {MinPriceCents: 500, MaxPriceCents: 100},
		"limit":      {Limit: MaxListingPageSize + 1},
		"offset":     {Offset: -1},
		"long query": {Query: strings.Repeat("a", maxSearchQueryLen+1)},
		"long tech":  {TechStack: []string{strings.Repeat("a", maxTechNameLen+1)}},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := NormalizeListingFilter(f)
			wantCode(t, err, "VALIDATION_FAILED")
		})
	}
}

// Integration test: requires TEST_DATABASE_URL.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || testing.Short() {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return pool
}

type testListing struct {
	name, category, billing, stage, status string
	stack                                  []string
	priceCents, mrrCents                   int64
	daysAgo                                int
	revenueVerified                        bool
	currency                               string // default USD
	traction                               map[string]int64
}

// insertListings creates listings whose names all contain token, so a search
// for token isolates them from other data in the database.
func insertListings(t *testing.T, pool *pgxpool.Pool, token string, ls []testListing) {
	t.Helper()
	ctx := context.Background()
	var owner uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'Seller', now()) RETURNING id`,
		"seller-"+uuid.NewString()+"@example.com").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	// `make test-server` shares the dev database: don't leave listings in the marketplace.
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = $1)`,
			`DELETE FROM products WHERE owner_id = $1`,
			`DELETE FROM users WHERE id = $1`,
		} {
			if _, err := pool.Exec(ctx, q, owner); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	for _, l := range ls {
		var productID uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO products (owner_id, name, tagline, category, billing_model, stage, tech_stack, started_on)
			VALUES ($1, $2, 'A product.', $3, $4, $5, $6, current_date - interval '14 months') RETURNING id`,
			owner, l.name+" "+token, l.category, l.billing, l.stage, l.stack).Scan(&productID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO listings (product_id, status, asking_price_cents, published_at, currency)
			VALUES ($1, $2, $3, now() - make_interval(days => $4), COALESCE(NULLIF($5, ''), 'USD'))`,
			productID, l.status, l.priceCents, l.daysAgo, l.currency); err != nil {
			t.Fatal(err)
		}
		if l.mrrCents > 0 {
			if _, err := pool.Exec(ctx, `
				INSERT INTO product_metrics (product_id, period, mrr_cents, paying_customers, source)
				VALUES ($1, date_trunc('month', current_date)::date, $2, 10, 'stripe'),
				       ($1, (date_trunc('month', current_date) - interval '1 month')::date, 1, 1, 'stripe')`,
				productID, l.mrrCents); err != nil {
				t.Fatal(err)
			}
		}
		if l.revenueVerified {
			if _, err := pool.Exec(ctx,
				`INSERT INTO product_verifications (product_id, kind, status) VALUES ($1, 'revenue', 'passed')`,
				productID); err != nil {
				t.Fatal(err)
			}
		}
		pos := 0
		for label, v := range l.traction {
			if _, err := pool.Exec(ctx,
				`INSERT INTO traction_signals (product_id, label, value, position) VALUES ($1, $2, $3, $4)`,
				productID, label, v, pos); err != nil {
				t.Fatal(err)
			}
			pos++
		}
	}
}

func names(page ListingPage, token string) []string {
	out := make([]string, len(page.Listings))
	for i, l := range page.Listings {
		out[i] = strings.TrimSuffix(l.Name, " "+token)
	}
	return out
}

func TestListingSearch(t *testing.T) {
	pool := newTestPool(t)
	svc := NewListingService(pool)
	ctx := context.Background()
	token := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]

	// USD needs a rate for price sorting; keep a real one if the database has it.
	if tag, err := pool.Exec(ctx, `INSERT INTO fx_rates (base, quote, rate_numeric, as_of)
		VALUES ('EUR','USD',1.1,current_date) ON CONFLICT DO NOTHING`); err == nil && tag.RowsAffected() == 1 {
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM fx_rates WHERE quote = 'USD'`) })
	}
	insertListings(t, pool, token, []testListing{
		{name: "Alpha", category: "developer_tools", billing: "subscription", stage: "post_revenue", status: "published",
			stack: []string{"Go", "Postgres"}, priceCents: 6_400_000, mrrCents: 214_000, daysAgo: 1, revenueVerified: true},
		{name: "Bravo", category: "finance", billing: "seat_based", stage: "post_revenue", status: "published",
			stack: []string{"Rails"}, priceCents: 2_200_000, mrrCents: 86_000, daysAgo: 2},
		{name: "Charlie", category: "developer_tools", billing: "usage_based", stage: "pre_revenue", status: "published",
			stack: []string{"Go"}, priceCents: 800_000, daysAgo: 3, traction: map[string]int64{"Waitlist": 1200}},
		{name: "Draft", category: "finance", billing: "subscription", stage: "post_revenue", status: "draft",
			stack: []string{"Go"}, priceCents: 100_000, daysAgo: 0},
		{name: "Sold", category: "finance", billing: "subscription", stage: "post_revenue", status: "sold",
			stack: []string{"Go"}, priceCents: 100_000, daysAgo: 0},
	})

	search := func(f repos.ListingFilter) ListingPage {
		t.Helper()
		f.Query = token
		page, err := svc.Search(ctx, f, nil)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	expect := func(t *testing.T, page ListingPage, want ...string) {
		t.Helper()
		got := names(page, token)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	t.Run("only published, newest first", func(t *testing.T) {
		page := search(repos.ListingFilter{})
		expect(t, page, "Alpha", "Bravo", "Charlie")
		if page.Total != 3 {
			t.Fatalf("total = %d", page.Total)
		}
	})
	t.Run("card fields", func(t *testing.T) {
		page := search(repos.ListingFilter{})
		a, c := page.Listings[0], page.Listings[2]
		if a.MRRCents == nil || *a.MRRCents != 214_000 || !a.RevenueVerified || a.AgeMonths != 14 || a.Currency != "USD" {
			t.Fatalf("alpha = %+v", a)
		}
		if c.MRRCents != nil || len(c.Traction) != 1 || c.Traction[0].Label != "Waitlist" || c.Traction[0].Value != 1200 {
			t.Fatalf("charlie = %+v", c)
		}
	})
	t.Run("category", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{Categories: []string{"developer_tools"}}), "Alpha", "Charlie")
	})
	t.Run("billing", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{BillingModels: []string{"seat_based", "usage_based"}}), "Bravo", "Charlie")
	})
	t.Run("stage", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{Stage: "pre_revenue"}), "Charlie")
	})
	t.Run("price range", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{MinPriceCents: 1_000_000, MaxPriceCents: 3_000_000}), "Bravo")
	})
	t.Run("revenue verified", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{RevenueVerified: true}), "Alpha")
	})
	t.Run("tech stack (any of)", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{TechStack: []string{"Rails", "Postgres"}}), "Alpha", "Bravo")
	})
	t.Run("sort by price", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{Sort: repos.SortPriceAsc}), "Charlie", "Bravo", "Alpha")
	})
	t.Run("sort by mrr puts pre-revenue last", func(t *testing.T) {
		expect(t, search(repos.ListingFilter{Sort: repos.SortMRRDesc}), "Alpha", "Bravo", "Charlie")
	})
	t.Run("pagination keeps total", func(t *testing.T) {
		page := search(repos.ListingFilter{Limit: 2, Offset: 2})
		expect(t, page, "Charlie")
		if page.Total != 3 {
			t.Fatalf("total = %d", page.Total)
		}
	})
	t.Run("search wildcards are literal", func(t *testing.T) {
		page, err := svc.Search(ctx, repos.ListingFilter{Query: token + "%"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 0 {
			t.Fatalf("%% should not act as a wildcard, got %d", page.Total)
		}
	})

	facets, err := svc.Facets(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(facets.TechStacks) == 0 {
		t.Fatal("expected tech stack facets")
	}
}

func TestPublicSettings(t *testing.T) {
	pool := newTestPool(t)
	s, err := NewSettingsService(pool).Public(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.SuccessFeeBps <= 0 {
		t.Fatalf("successFeeBps = %d", s.SuccessFeeBps)
	}
	switch s.EscrowFeePayer {
	case "buyer", "seller", "split":
	default:
		t.Fatalf("escrowFeePayer = %q", s.EscrowFeePayer)
	}
	switch s.ListingReviewMode {
	case "off", "first_listing", "all":
	default:
		t.Fatalf("listingReviewMode = %q", s.ListingReviewMode)
	}
}

func TestListingPriceSortAcrossCurrencies(t *testing.T) {
	pool := newTestPool(t)
	svc := NewListingService(pool)
	ctx := context.Background()
	token := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]

	// Test-only currencies, so real rates in a shared database are untouched.
	// AAA is worth 0.5 EUR a unit (rate 2), BBB a hundredth (rate 100), CCC has no rate.
	if _, err := pool.Exec(ctx, `INSERT INTO fx_rates (base, quote, rate_numeric, as_of) VALUES
		('EUR','AAA',2,current_date),('EUR','BBB',100,current_date)`); err != nil {
		t.Skipf("cannot insert fx rates: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM fx_rates WHERE quote IN ('AAA','BBB')`)
	})

	insertListings(t, pool, token, []testListing{
		// Small has the most raw cents and the highest EUR price; NoRate has no rate.
		{name: "Big", category: "finance", billing: "subscription", stage: "post_revenue", status: "published",
			stack: []string{"Go"}, priceCents: 1_000, currency: "AAA", daysAgo: 1},
		{name: "Small", category: "finance", billing: "subscription", stage: "post_revenue", status: "published",
			stack: []string{"Go"}, priceCents: 5_000_000, currency: "BBB", daysAgo: 2},
		{name: "Mid", category: "finance", billing: "subscription", stage: "post_revenue", status: "published",
			stack: []string{"Go"}, priceCents: 100, currency: "EUR", daysAgo: 3},
		{name: "NoRate", category: "finance", billing: "subscription", stage: "post_revenue", status: "published",
			stack: []string{"Go"}, priceCents: 1, currency: "CCC", daysAgo: 4},
	})
	order := func(sort string) string {
		page, err := svc.Search(ctx, repos.ListingFilter{Query: token, Sort: sort}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(names(page, token), ",")
	}
	// Small: 5,000,000/100 = 50,000 EUR-cents; Big: 1,000/2 = 500; Mid: 100.
	if got, want := order(repos.SortPriceAsc), "Mid,Big,Small,NoRate"; got != want {
		t.Fatalf("asc = %s, want %s", got, want)
	}
	if got, want := order(repos.SortPriceDesc), "Small,Big,Mid,NoRate"; got != want {
		t.Fatalf("desc = %s, want %s", got, want)
	}
}
