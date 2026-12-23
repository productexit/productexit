package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/repos"
)

// duringImport runs do once, while the provider is answering, then forwards.
func duringImport(srv *httptest.Server, do func()) {
	next := srv.Config.Handler
	var once sync.Once
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(do)
		next.ServeHTTP(w, r)
	})
}

func wantStillDisconnected(t *testing.T, pool *pgxpool.Pool, product uuid.UUID, source, verification string) {
	t.Helper()
	src, err := repos.RevenueSource(t.Context(), pool, product, source)
	if err != nil || src.DisconnectedAt == nil {
		t.Fatalf("source = %+v, %v; want disconnected", src, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM product_verifications WHERE product_id = $1 AND kind = $2 AND status = 'passed'`, product, verification); n != 0 {
		t.Errorf("%s still counts as verified after the disconnect", verification)
	}
}

func TestRevenueDisconnectedDuringAnImportStaysDisconnected(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	fake := newFakePaddle(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)).WithAPIKeyProviders(fake.srv.URL, "", "")
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, NewStudioService(pool), seller, "Racing import")
	if err := svc.ConnectAPIKey(ctx, seller, product, "paddle", fake.goodKey); err != nil {
		t.Fatal(err)
	}
	src, err := repos.RevenueSource(ctx, pool, product, "paddle")
	if err != nil {
		t.Fatal(err)
	}
	duringImport(fake.srv, func() {
		if err := svc.DisconnectAPIKey(ctx, seller, product, "paddle"); err != nil {
			t.Error(err)
		}
	})
	svc.syncSource(ctx, src)
	wantStillDisconnected(t, pool, product, "paddle", "revenue")
	if n := countRows(t, pool, `SELECT count(*) FROM product_metrics WHERE product_id = $1 AND source = 'paddle'`, product); n != 0 {
		t.Errorf("%d months were saved after the disconnect", n)
	}
}

func TestTrafficDisconnectedDuringAnImportStaysDisconnected(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	domain := "race-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12] + ".example"
	fake := newFakePlausible(t, domain)
	svc := newTrafficTest(t, pool, fake)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product, _ := insertPricedListing(t, pool, seller, 100_000, false, false)
	if err := repos.MarkDomainVerified(ctx, pool, product, domain, "TXT record found"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConnectPlausible(ctx, seller, product, fake.key.Load().(string), domain); err != nil {
		t.Fatal(err)
	}
	src, err := repos.RevenueSource(ctx, pool, product, "plausible")
	if err != nil {
		t.Fatal(err)
	}
	duringImport(fake.srv, func() {
		if err := svc.DisconnectPlausible(ctx, seller, product); err != nil {
			t.Error(err)
		}
	})
	svc.syncSource(ctx, src)
	wantStillDisconnected(t, pool, product, "plausible", "traffic")
}
