package service

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripeconnect"
)

// fakeConnect answers the OAuth and list endpoints. Two subscriptions: one that
// has run for 14 months, and one that started 6 months ago and ended 2 months ago.
type fakeConnect struct {
	srv        *httptest.Server
	account    string
	deauthed   atomic.Int32
	listCalls  atomic.Int32
	lastBearer atomic.Value
}

func newFakeConnect(t *testing.T) *fakeConnect {
	t.Helper()
	f := &fakeConnect{account: "acct_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]}
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	ago := func(months int) int64 { return first.AddDate(0, -months, 5).Unix() }
	subs := fmt.Sprintf(`{"has_more":false,"data":[
	 {"id":"sub_a","customer":"cus_a","status":"active","currency":"usd","start_date":%d,"items":{"data":[{"quantity":1,"price":{"unit_amount":20000,"recurring":{"interval":"month","interval_count":1}}}]}},
	 {"id":"sub_b","customer":"cus_b","status":"canceled","currency":"usd","start_date":%d,"ended_at":%d,"canceled_at":%d,"items":{"data":[{"quantity":1,"price":{"unit_amount":10000,"recurring":{"interval":"month","interval_count":1}}}]}}]}`,
		ago(14), ago(6), ago(2), ago(2))
	invoices := fmt.Sprintf(`{"has_more":false,"data":[{"id":"in_1","status":"paid","amount_paid":20000,"currency":"usd","created":%d,"status_transitions":{"paid_at":%d}}]}`, ago(1), ago(1))
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch {
		case r.URL.Path == "/oauth/token":
			if r.PostForm.Get("code") != "good-code" {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			_, _ = fmt.Fprintf(w, `{"access_token":"sk_seller","stripe_user_id":%q,"livemode":false}`, f.account)
		case r.URL.Path == "/oauth/deauthorize":
			f.deauthed.Add(1)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/subscriptions"):
			f.listCalls.Add(1)
			f.lastBearer.Store(r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(subs))
		case strings.HasSuffix(r.URL.Path, "/invoices"):
			_, _ = w.Write([]byte(invoices))
		default:
			_, _ = w.Write([]byte(`{"has_more":false,"data":[]}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeConnect) client() *stripeconnect.Client {
	return stripeconnect.New(func() stripeconnect.Config {
		return stripeconnect.Config{ClientID: "ca_test", SecretKey: "sk_platform", APIBase: f.srv.URL + "/v1", ConnectBase: f.srv.URL}
	})
}

func newRevenueTest(t *testing.T, pool *pgxpool.Pool, f *fakeConnect) *RevenueService {
	t.Helper()
	store, err := integrations.NewStore(pool, "test-key", false)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewRevenueService(pool, mapSettings{"STRIPE_CONNECT_CLIENT_ID": "ca_test"}, store, slog.New(slog.DiscardHandler),
		RevenueOptions{StateKey: "state-secret", AllowUnsignedWebhooks: true})
	return svc.WithClient(f.client())
}

func stateOf(t *testing.T, authorizeURL string) string {
	t.Helper()
	u, err := url.Parse(authorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

func newPostRevenueProduct(t *testing.T, pool *pgxpool.Pool, studio *StudioService, owner uuid.UUID, name string) uuid.UUID {
	t.Helper()
	p, err := studio.CreateProduct(context.Background(), owner, CreateProductInput{
		Name: name, Tagline: "t", Description: "d", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func TestStripeConnectImportAndDisconnect(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakeConnect(t)
	svc := newRevenueTest(t, pool, fake)
	studio := NewStudioService(pool)

	seller, other := newUser(t, pool, "Seller"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, other)
	product := newPostRevenueProduct(t, pool, studio, seller, "Metered")
	product2 := newPostRevenueProduct(t, pool, studio, seller, "Second")

	// Someone else's product can't be connected.
	if _, err := svc.StripeAuthorizeURL(ctx, other, product); err == nil {
		t.Fatal("non-owner got an authorize URL")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}

	authURL, err := svc.StripeAuthorizeURL(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	if u.Query().Get("scope") != "read_only" || u.Query().Get("client_id") != "ca_test" {
		t.Fatalf("authorize url = %s", authURL)
	}
	state := stateOf(t, authURL)

	// A forged or tampered state is refused, and so is a bad code.
	if _, err := svc.StripeCallback(ctx, "good-code", state+"x"); err == nil {
		t.Fatal("tampered state accepted")
	}
	if _, err := svc.StripeCallback(ctx, "bad-code", state); err == nil {
		t.Fatal("bad code accepted")
	}
	expired := &RevenueService{key: svc.key, now: func() time.Time { return time.Now().Add(11 * time.Minute) }}
	if _, _, err := expired.verifyState(state, expired.now()); err == nil {
		t.Fatal("state older than 10 minutes accepted")
	}

	got, err := svc.StripeCallback(ctx, "good-code", state)
	if err != nil || got != product {
		t.Fatalf("callback = %v, %v", got, err)
	}
	// The token is stored encrypted, never in the clear.
	src, err := repos.RevenueSource(ctx, pool, product, "stripe")
	if err != nil || src.ExternalRef != fake.account || src.TokenEnc == "" || strings.Contains(src.TokenEnc, "sk_seller") {
		t.Fatalf("source = %+v err = %v", src, err)
	}

	// The same Stripe account can't back a second product.
	state2 := stateOf(t, mustURL(t, svc, seller, product2))
	if _, err := svc.StripeCallback(ctx, "good-code", state2); err == nil {
		t.Fatal("account linked twice")
	} else {
		wantCode(t, err, "SOURCE_ALREADY_LINKED")
	}

	// The importer runs on the seller's token and fills metrics.
	if n := svc.SyncDue(ctx); n < 1 {
		t.Fatalf("synced %d sources", n)
	}
	if b, _ := fake.lastBearer.Load().(string); b != "Bearer sk_seller" {
		t.Fatalf("import used %q instead of the seller's token", b)
	}
	var months, verified int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int, count(*) FILTER (WHERE source = 'stripe')::int FROM product_metrics WHERE product_id = $1`, product).Scan(&months, &verified); err != nil {
		t.Fatal(err)
	}
	if months != 25 || verified != 25 {
		t.Fatalf("months = %d stripe = %d, want 25", months, verified)
	}
	var mrr int64
	var customers int
	if err := pool.QueryRow(ctx, `SELECT mrr_cents, paying_customers FROM product_metrics WHERE product_id = $1 AND source = 'stripe' ORDER BY period DESC LIMIT 1`, product).Scan(&mrr, &customers); err != nil {
		t.Fatal(err)
	}
	if mrr != 20000 || customers != 1 {
		t.Fatalf("current MRR = %d customers = %d", mrr, customers)
	}
	var vStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM product_verifications WHERE product_id = $1 AND kind = 'revenue'`, product).Scan(&vStatus); err != nil || vStatus != "passed" {
		t.Fatalf("verification = %q %v", vStatus, err)
	}
	metrics, err := repos.SaaSMetricsFor(ctx, pool, product)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]models.SaaSMetric{}
	for _, m := range metrics {
		keys[m.Key] = m
	}
	for _, k := range []string{"growth_3m", "gross_churn", "logo_churn", "arpu", "top_customer"} {
		if keys[k].Source != "verified" {
			t.Errorf("metric %s = %+v, want verified", k, keys[k])
		}
	}
	p, err := studio.Product(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	var stripeSrc *models.Source
	for i := range p.Sources {
		if p.Sources[i].Kind == "stripe" {
			stripeSrc = &p.Sources[i]
		}
	}
	if stripeSrc == nil || stripeSrc.SyncStatus != "idle" || stripeSrc.LastSyncedAt == nil || stripeSrc.DisconnectedAt != nil {
		t.Fatalf("studio source = %+v", stripeSrc)
	}
	if !p.RevenueVerified || p.SuggestedRange == nil || !p.SuggestedRange.Verified || p.SuggestedRange.LowCents >= p.SuggestedRange.HighCents {
		t.Fatalf("studio product: verified=%v range=%+v", p.RevenueVerified, p.SuggestedRange)
	}

	// A second sync isn't due for a day.
	before := fake.listCalls.Load()
	svc.SyncDue(ctx)
	if fake.listCalls.Load() != before {
		t.Fatal("source synced again before it was due")
	}

	// Disconnect: revoked on Stripe, token gone, history kept and stamped.
	if err := svc.DisconnectStripe(ctx, other, product); err == nil {
		t.Fatal("non-owner disconnected")
	}
	if err := svc.DisconnectStripe(ctx, seller, product); err != nil {
		t.Fatal(err)
	}
	if fake.deauthed.Load() != 1 {
		t.Fatalf("deauthorize calls = %d", fake.deauthed.Load())
	}
	src, _ = repos.RevenueSource(ctx, pool, product, "stripe")
	if src.TokenEnc != "" || src.DisconnectedAt == nil {
		t.Fatalf("source after disconnect = %+v", src)
	}
	var stamped, left int
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE source_disconnected_at IS NOT NULL)::int, count(*)::int FROM product_metrics WHERE product_id = $1`, product).Scan(&stamped, &left)
	if left != 24 || stamped != 24 {
		t.Fatalf("after disconnect: %d rows, %d stamped (history kept, current partial month dropped)", left, stamped)
	}
	_ = pool.QueryRow(ctx, `SELECT status FROM product_verifications WHERE product_id = $1 AND kind = 'revenue'`, product).Scan(&vStatus)
	if vStatus == "passed" {
		t.Fatal("revenue still verified after disconnect")
	}
	if err := svc.DisconnectStripe(ctx, seller, product); err == nil {
		t.Fatal("disconnected twice")
	}
	// The account is free again for another product.
	state3 := stateOf(t, mustURL(t, svc, seller, product2))
	if _, err := svc.StripeCallback(ctx, "good-code", state3); err != nil {
		t.Fatalf("relink after disconnect: %v", err)
	}

	// A deauthorized webhook from Stripe ends the link too.
	body := fmt.Sprintf(`{"type":"account.application.deauthorized","account":%q}`, fake.account)
	if err := svc.HandleConnectWebhook(ctx, []byte(body), ""); err != nil {
		t.Fatal(err)
	}
	src, _ = repos.RevenueSource(ctx, pool, product2, "stripe")
	if src.DisconnectedAt == nil || src.TokenEnc != "" {
		t.Fatalf("webhook did not disconnect: %+v", src)
	}
	if err := svc.HandleConnectWebhook(ctx, []byte(`{"type":"charge.succeeded","account":"x"}`), ""); err != nil {
		t.Fatal(err)
	}
	// With a secret configured, an unsigned event is refused.
	svc.settings = mapSettings{"STRIPE_CONNECT_WEBHOOK_SECRET": "whsec_x"}
	if err := svc.HandleConnectWebhook(ctx, []byte(body), "t=1,v1=bad"); err == nil {
		t.Fatal("bad signature accepted")
	}
}

func mustURL(t *testing.T, svc *RevenueService, owner, product uuid.UUID) string {
	t.Helper()
	u, err := svc.StripeAuthorizeURL(context.Background(), owner, product)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestRevokedTokenDisconnectsOnSync(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakeConnect(t)
	revoked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/oauth/") {
			fake.srv.Config.Handler.ServeHTTP(w, r)
			return
		}
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"code":"authentication_required"}}`))
	}))
	t.Cleanup(revoked.Close)
	svc := newRevenueTest(t, pool, fake).WithClient(stripeconnect.New(func() stripeconnect.Config {
		return stripeconnect.Config{ClientID: "ca_test", SecretKey: "sk", APIBase: revoked.URL + "/v1", ConnectBase: revoked.URL}
	}))
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "Revoked")
	if _, err := svc.StripeCallback(ctx, "good-code", stateOf(t, mustURL(t, svc, seller, product))); err != nil {
		t.Fatal(err)
	}
	svc.SyncDue(ctx)
	src, _ := repos.RevenueSource(ctx, pool, product, "stripe")
	if src.DisconnectedAt == nil {
		t.Fatal("a revoked token should end the connection")
	}
	p, _ := studio.Product(ctx, seller, product)
	for _, s := range p.Sources {
		if s.Kind == "stripe" && !strings.Contains(s.SyncNote, "revoked") {
			t.Fatalf("source note = %q", s.SyncNote)
		}
	}
}

func TestImportRaisesNewMetricsOncePerChangedMonth(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakeConnect(t)
	svc := newRevenueTest(t, pool, fake)

	seller, open, hiddenW := newUser(t, pool, "Seller"), newUser(t, pool, "Open"), newUser(t, pool, "Hidden")
	cleanupUsers(t, pool, seller, open, hiddenW)
	product, listing := insertPricedListing(t, pool, seller, 100000, false, false)
	// Watchers rows and events go with the users; the listing with the seller.
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{financials}' WHERE id = $1`, product)
	for _, u := range []uuid.UUID{open, hiddenW} {
		if err := repos.Watch(ctx, pool, u, listing); err != nil {
			t.Fatal(err)
		}
	}
	// One watcher has signed the NDA and so may see the figures.
	exec(t, pool, `UPDATE products SET nda_mode = 'none' WHERE id = $1`, product)
	if _, err := svc.StripeCallback(ctx, "good-code", stateOf(t, mustURL(t, svc, seller, product))); err != nil {
		t.Fatal(err)
	}
	sync := func() {
		src, err := repos.RevenueSource(ctx, pool, product, "stripe")
		if err != nil {
			t.Fatal(err)
		}
		svc.syncSource(ctx, src)
	}
	count := func(user uuid.UUID) int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM watch_events WHERE user_id = $1 AND kind = 'new_metrics'`, user).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	sync()
	if count(open) != 1 || count(hiddenW) != 1 {
		t.Fatalf("first import events = %d, %d, want 1 each", count(open), count(hiddenW))
	}
	sync() // identical data
	if count(open) != 1 || count(hiddenW) != 1 {
		t.Fatalf("identical re-import raised events: %d, %d", count(open), count(hiddenW))
	}
	// A past month's stored figures change; the re-import restores them.
	exec(t, pool, `UPDATE product_metrics SET mrr_cents = mrr_cents + 1
		WHERE product_id = $1 AND source = 'stripe'
		  AND period = date_trunc('month', now() AT TIME ZONE 'UTC')::date - interval '1 month'`, product)
	sync()
	if count(open) != 2 || count(hiddenW) != 2 {
		t.Fatalf("changed month events = %d, %d, want 2 each", count(open), count(hiddenW))
	}
	sync()
	if count(open) != 2 {
		t.Fatalf("re-import after the change raised an event: %d", count(open))
	}

	// With financials hidden, the bell text stays generic and shows no figures.
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{financials}' WHERE id = $1`, product)
	exec(t, pool, `UPDATE product_metrics SET mrr_cents = mrr_cents + 1
		WHERE product_id = $1 AND source = 'stripe'
		  AND period = date_trunc('month', now() AT TIME ZONE 'UTC')::date - interval '2 month'`, product)
	sync()
	var detail string
	if err := pool.QueryRow(ctx, `SELECT detail FROM watch_events WHERE user_id = $1 AND kind = 'new_metrics' ORDER BY id DESC LIMIT 1`, hiddenW).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if detail != "generic" || !strings.Contains(watchEventTitle(WatchNewMetrics, "X", detail), "updated metrics") {
		t.Fatalf("hidden watcher detail = %q", detail)
	}
}
