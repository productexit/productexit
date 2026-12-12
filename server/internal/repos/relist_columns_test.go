package repos

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"testing"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/migrations"
)

// Every listings column is either carried to a relisted auction or reset on
// purpose, so a new seller setting can't be forgotten. Integration test:
// requires TEST_DATABASE_URL.
func TestRelistCoversEveryListingColumn(t *testing.T) {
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
	var columns []string
	if err := pool.QueryRow(ctx, `SELECT array_agg(attname::text) FROM pg_attribute
		WHERE attrelid = 'listings'::regclass AND attnum > 0 AND NOT attisdropped`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	for _, c := range columns {
		carried, reset := slices.Contains(relistCarriedColumns, c), slices.Contains(relistResetColumns, c)
		if carried == reset {
			t.Errorf("listings.%s: carried=%v reset=%v; add it to exactly one of relistCarriedColumns (a seller's choice) and relistResetColumns", c, carried, reset)
		}
	}
	for _, c := range append(slices.Clone(relistCarriedColumns), relistResetColumns...) {
		if !slices.Contains(columns, c) {
			t.Errorf("listings has no column %s", c)
		}
	}
}
