package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/repos"
)

// fakePlausible answers the Stats API v2 query endpoint for one key and one
// site: 1,000 visitors and 3,000 pageviews in each month that has data.
type fakePlausible struct {
	srv  *httptest.Server
	key  atomic.Value
	site string
}

func newFakePlausible(t *testing.T, site string) *fakePlausible {
	t.Helper()
	f := &fakePlausible{site: site}
	f.key.Store("plausible-" + strings.ReplaceAll(uuid.NewString(), "-", ""))
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/query" || r.Header.Get("Authorization") != "Bearer "+f.key.Load().(string) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"Invalid API key"}`))
			return
		}
		var q struct {
			SiteID     string   `json:"site_id"`
			Dimensions []string `json:"dimensions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		if q.SiteID != f.site {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"Site not found"}`))
			return
		}
		if len(q.Dimensions) == 0 {
			_, _ = w.Write([]byte(`{"results":[{"metrics":[12],"dimensions":[]}]}`))
			return
		}
		now := time.Now().UTC()
		var rows []string
		for i := 0; i < 3; i++ {
			m := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -i, 0)
			rows = append(rows, `{"metrics":[1000,3000],"dimensions":["`+m.Format("2006-01-02")+`"]}`)
		}
		_, _ = w.Write([]byte(`{"results":[` + strings.Join(rows, ",") + `]}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func newTrafficTest(t *testing.T, pool *pgxpool.Pool, f *fakePlausible) *TrafficService {
	t.Helper()
	store, err := integrations.NewStore(pool, "test-key", false)
	if err != nil {
		t.Fatal(err)
	}
	return NewTrafficService(pool, mapSettings{}, store, slog.New(slog.DiscardHandler)).WithPlausibleBase(f.srv.URL)
}

func TestPlausibleConnectImportMaskAndDisconnect(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	domain := "traffic-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12] + ".example"
	fake := newFakePlausible(t, "app."+domain)
	svc := newTrafficTest(t, pool, fake)
	key := fake.key.Load().(string)

	seller, other := newUser(t, pool, "Seller"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, other)
	product, listing := insertPricedListing(t, pool, seller, 100000, false, false)
	endEarlyAccess(t, pool, listing)

	// No verified domain yet.
	err := svc.ConnectPlausible(ctx, seller, product, key, "app."+domain)
	wantCode(t, err, "DOMAIN_NOT_VERIFIED")
	if err := repos.MarkDomainVerified(ctx, pool, product, domain, "TXT record found"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, svc.ConnectPlausible(ctx, other, product, key, "app."+domain), "NOT_FOUND")
	wantCode(t, svc.ConnectPlausible(ctx, seller, product, key, "other.example"), "SITE_DOMAIN_MISMATCH")
	err = svc.ConnectPlausible(ctx, seller, product, "wrong-key-value", "app."+domain)
	wantCode(t, err, "INVALID_API_KEY")
	if strings.Contains(err.Error(), "wrong-key-value") {
		t.Fatal("error echoes the key")
	}
	if src, err := repos.RevenueSource(ctx, pool, product, "plausible"); err == nil && src.TokenEnc != "" {
		t.Fatalf("a rejected key was stored: %+v", src)
	}

	if err := svc.ConnectPlausible(ctx, seller, product, " "+key+"\n", "https://App."+domain+"/"); err != nil {
		t.Fatal(err)
	}
	src, err := repos.RevenueSource(ctx, pool, product, "plausible")
	if err != nil || src.TokenEnc == "" || strings.Contains(src.TokenEnc, key) || src.ExternalRef != "app."+domain {
		t.Fatalf("source = %+v err = %v (key must be sealed)", src, err)
	}

	// Import: 24 months + the current one, three with traffic.
	src, ok, err := repos.ClaimDueTrafficSource(ctx, pool, time.Minute)
	for ok && err == nil && src.ProductID != product {
		// Another product's row in a shared database; leave it for its own run.
		exec(t, pool, `UPDATE product_sources SET sync_status = 'idle', next_sync_at = now() + interval '1 hour' WHERE id = $1`, src.ID)
		src, ok, err = repos.ClaimDueTrafficSource(ctx, pool, time.Minute)
	}
	if err != nil || !ok {
		t.Fatalf("claim ok=%v err=%v", ok, err)
	}
	svc.syncSource(ctx, src)
	var months int
	var visitors int64
	if err := pool.QueryRow(ctx, `SELECT count(*)::int, sum(visitors) FROM product_traffic WHERE product_id = $1`, product).Scan(&months, &visitors); err != nil {
		t.Fatal(err)
	}
	if months != 25 || visitors != 3000 {
		t.Fatalf("months = %d visitors = %d", months, visitors)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM product_verifications WHERE product_id = $1 AND kind = 'traffic'`, product).Scan(&status); err != nil || status != "passed" {
		t.Fatalf("verification = %q %v", status, err)
	}

	listings := NewListingService(pool)
	d, err := listings.Detail(ctx, listing, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Traffic == nil || len(d.Traffic.Months) != 24 || d.Traffic.Months[23].Visitors != 1000 || d.Traffic.SyncedAt == nil || d.Traffic.VerifiedUntil != nil {
		t.Fatalf("traffic = %+v", d.Traffic)
	}
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{traction}' WHERE id = $1`, product)
	if d, err = listings.Detail(ctx, listing, nil); err != nil || d.Traffic != nil {
		t.Fatalf("traction NDA left traffic: %+v err=%v", d.Traffic, err)
	}
	exec(t, pool, `UPDATE products SET nda_mode = 'none', nda_hidden = '{}' WHERE id = $1`, product)

	// The key is revoked on Plausible: the next import disconnects.
	fake.key.Store("rotated")
	exec(t, pool, `UPDATE product_sources SET next_sync_at = now() - interval '1 second' WHERE id = $1`, src.ID)
	src, _ = repos.RevenueSource(ctx, pool, product, "plausible")
	svc.syncSource(ctx, src)
	src, _ = repos.RevenueSource(ctx, pool, product, "plausible")
	if src.DisconnectedAt == nil || src.TokenEnc != "" {
		t.Fatalf("revoked key kept: %+v", src)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM product_verifications WHERE product_id = $1 AND kind = 'traffic'`, product).Scan(&status); err != nil || status != "failed" {
		t.Fatalf("verification after revoke = %q %v", status, err)
	}
	var stamped, left int
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE source_disconnected_at IS NOT NULL)::int, count(*)::int FROM product_traffic WHERE product_id = $1`, product).Scan(&stamped, &left)
	if left != 24 || stamped != 24 {
		t.Fatalf("%d rows, %d stamped", left, stamped)
	}
	if d, err = listings.Detail(ctx, listing, nil); err != nil || d.Traffic == nil || d.Traffic.VerifiedUntil == nil {
		t.Fatalf("after disconnect traffic = %+v err=%v", d.Traffic, err)
	}
	wantCode(t, svc.DisconnectPlausible(ctx, seller, product), "NOT_FOUND")

	// Reconnect, then disconnect by hand.
	fake.key.Store(key)
	if err := svc.ConnectPlausible(ctx, seller, product, key, "app."+domain); err != nil {
		t.Fatal(err)
	}
	wantCode(t, svc.DisconnectPlausible(ctx, other, product), "NOT_FOUND")
	if err := svc.DisconnectPlausible(ctx, seller, product); err != nil {
		t.Fatal(err)
	}
	src, _ = repos.RevenueSource(ctx, pool, product, "plausible")
	if src.DisconnectedAt == nil || src.TokenEnc != "" {
		t.Fatalf("after disconnect = %+v", src)
	}
}
