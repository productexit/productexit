package seeds_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/sellbility/sellbility/server/internal/db"
	"github.com/sellbility/sellbility/server/internal/migrate"
	"github.com/sellbility/sellbility/server/migrations"
	"github.com/sellbility/sellbility/server/seeds"
)

// Runs the dev seed twice inside a transaction that is rolled back, so the
// shared dev database is left untouched. Requires TEST_DATABASE_URL.
func TestDevSeedApplies(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || testing.Short() {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, u := range seeds.DemoUsers {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, password_hash, display_name, headline, kyc_status)
			VALUES ($1, $2, 'x', $3, $4, $5) ON CONFLICT (id) DO NOTHING`, u.ID, u.Email, u.Name, u.Headline, u.KYC); err != nil {
			t.Fatal(err)
		}
	}
	// Twice: the seed must be idempotent.
	for i := range 2 {
		if _, err := tx.Exec(ctx, seeds.DevSQL); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	count := func(sql string) int {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	assertCount := func(name, sql string, want int) {
		t.Helper()
		if got := count(sql); got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
	catalog := `p.id::text LIKE '10000000-0000-4000-8000-0000000001%'`

	assertCount("catalogue products", `SELECT count(*) FROM products p WHERE `+catalog, 14)
	assertCount("catalogue listings published", `SELECT count(*) FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.status = 'published' AND `+catalog, 14)
	assertCount("12 months per post-revenue product", `SELECT count(*) FROM product_metrics m JOIN products p ON p.id = m.product_id
		WHERE `+catalog, 10*12)
	assertCount("no duplicate services after re-run", `SELECT count(*) FROM (SELECT product_id, position FROM product_services
		GROUP BY 1, 2 HAVING count(*) > 1) d`, 0)
	assertCount("no duplicate inclusions after re-run", `SELECT count(*) FROM (SELECT listing_id, position FROM listing_inclusions
		GROUP BY 1, 2 HAVING count(*) > 1) d`, 0)
	if n := count(`SELECT count(*) FROM listings WHERE status = 'published'`); n < 6+14 {
		t.Errorf("published listings = %d, want at least 20", n)
	}

	assertCount("live auctions", `SELECT count(*) FROM listings WHERE listing_type = 'auction' AND status = 'published'
		AND id::text LIKE '20000000-0000-4000-8000-0000000001%'`, 4)
	var bids, current int64
	if err := tx.QueryRow(ctx, `SELECT bid_count, current_bid_cents FROM listings WHERE id = '20000000-0000-4000-8000-000000000105'`).
		Scan(&bids, &current); err != nil {
		t.Fatal(err)
	}
	if bids != 5 || current != 4_700_000 {
		t.Errorf("Pricepeek auction state = %d bids, %d current", bids, current)
	}

	// Latest month lands exactly on the stated MRR.
	var mrr int64
	if err := tx.QueryRow(ctx, `SELECT mrr_cents FROM product_metrics
		WHERE product_id = '10000000-0000-4000-8000-000000000102' AND period = date_trunc('month', current_date)::date`).
		Scan(&mrr); err != nil {
		t.Fatal(err)
	}
	if mrr != 1_140_000 {
		t.Errorf("Tallymatch latest MRR = %d", mrr)
	}
}
