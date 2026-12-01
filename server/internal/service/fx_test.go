package service

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/migrations"
)

const ecbTestFeed = `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
<Cube><Cube time='2026-11-24'><Cube currency='USD' rate='1.0800'/><Cube currency='GBP' rate='0.8600'/></Cube></Cube>
</gesmes:Envelope>`

// newFXTestPool opens the test database and restores the rates table to its
// previous contents afterwards, so a shared dev database keeps its real rates.
func newFXTestPool(t *testing.T) *pgxpool.Pool {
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
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	type row struct {
		quote, rate string
		asOf        time.Time
	}
	rows, err := pool.Query(ctx, `SELECT quote, rate_numeric::text, as_of FROM fx_rates WHERE base = 'EUR'`)
	if err != nil {
		t.Fatal(err)
	}
	var saved []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.quote, &r.rate, &r.asOf); err != nil {
			t.Fatal(err)
		}
		saved = append(saved, r)
	}
	rows.Close()
	// Start from an empty table, so only this test's feed is stored and the snapshot above is what comes back.
	if _, err := pool.Exec(ctx, `DELETE FROM fx_rates WHERE base = 'EUR'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM fx_rates WHERE base = 'EUR'`)
		for _, r := range saved {
			_, _ = pool.Exec(ctx, `INSERT INTO fx_rates (base, quote, rate_numeric, as_of) VALUES ('EUR', $1, $2::numeric, $3)`,
				r.quote, r.rate, r.asOf)
		}
	})
	return pool
}

func feedServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFXRefreshStoresRatesAndKeepsTheLastGood(t *testing.T) {
	pool := newFXTestPool(t)
	ctx := context.Background()
	good := feedServer(t, http.StatusOK, ecbTestFeed)
	svc := NewFXService(pool, slog.New(slog.NewTextHandler(io.Discard, nil))).WithFeedURL(good.URL)
	if err := svc.Refresh(ctx); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	rates, err := repos.LoadFXRates(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if !rates.Has("USD") || !rates.Has("GBP") || rates.AsOf.Format("2006-01-02") != "2026-11-24" {
		t.Fatalf("stored rates = has USD %v, GBP %v, as of %v", rates.Has("USD"), rates.Has("GBP"), rates.AsOf)
	}

	// A failing feed is an error, and the stored rates are left alone.
	bad := feedServer(t, http.StatusInternalServerError, "oops")
	if err := svc.WithFeedURL(bad.URL).Refresh(ctx); err == nil {
		t.Fatal("a 500 from the feed must be an error")
	}
	after, err := repos.LoadFXRates(ctx, pool)
	if err != nil || !after.Has("USD") {
		t.Fatalf("rates after failed refresh: has USD %v, err %v", after.Has("USD"), err)
	}
}
