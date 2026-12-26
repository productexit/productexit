package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripeconnect"
)

// fakeKeyProvider answers like Paddle (/subscriptions, /transactions,
// /adjustments) and Lemon Squeezy (/users/me, /stores, /variants, ...) with one
// active 100.00 a month subscription that started 4 months ago.
type fakeKeyProvider struct {
	srv     *httptest.Server
	goodKey string
	calls   atomic.Int32
	bearer  atomic.Value
}

func newFakePaddle(t *testing.T) *fakeKeyProvider {
	t.Helper()
	f := &fakeKeyProvider{goodKey: "pdl_live_apikey_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	now := time.Now().UTC()
	started := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -4, 3).Format(time.RFC3339)
	billed := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 3).Format(time.RFC3339)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.goodKey {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error":{"code":"forbidden"}}`))
			return
		}
		f.bearer.Store(r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/subscriptions":
			f.calls.Add(1)
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"sub_1","status":"active","customer_id":"ctm_1","currency_code":"USD","started_at":%q,
			  "items":[{"status":"active","quantity":1,"price":{"unit_price":{"amount":"10000"},"billing_cycle":{"interval":"month","frequency":1}}}]}],
			  "meta":{"pagination":{"has_more":false}}}`, started)
		case "/transactions":
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"txn_1","status":"completed","currency_code":"USD","billed_at":%q,"details":{"totals":{"total":"11000","tax":"1000"}}}],"meta":{"pagination":{"has_more":false}}}`, billed)
		default:
			_, _ = w.Write([]byte(`{"data":[],"meta":{"pagination":{"has_more":false}}}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func newFakeLemon(t *testing.T) *fakeKeyProvider {
	t.Helper()
	f := &fakeKeyProvider{goodKey: "lskey_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	now := time.Now().UTC()
	started := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -4, 3).Format("2006-01-02T15:04:05.000000Z")
	billed := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 3).Format("2006-01-02T15:04:05.000000Z")
	userID := fmt.Sprint(time.Now().UnixNano() % 1_000_000_000)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.goodKey {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"errors":[{"status":"401"}]}`))
			return
		}
		f.bearer.Store(r.Header.Get("Authorization"))
		page := `"meta":{"page":{"currentPage":1,"lastPage":1}}`
		switch r.URL.Path {
		case "/users/me":
			_, _ = fmt.Fprintf(w, `{"data":{"id":%q,"type":"users"}}`, userID)
		case "/stores":
			_, _ = w.Write([]byte(`{"data":[{"id":"7","attributes":{"currency":"USD"}}],` + page + `}`))
		case "/variants":
			_, _ = w.Write([]byte(`{"data":[{"id":"9","attributes":{"price":10000,"is_subscription":true,"interval":"month","interval_count":1}}],` + page + `}`))
		case "/subscriptions":
			f.calls.Add(1)
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"1","attributes":{"store_id":7,"customer_id":5,"variant_id":9,"status":"active","created_at":%q,"first_subscription_item":{"quantity":1}}}],`+page+`}`, started)
		case "/subscription-invoices":
			_, _ = fmt.Fprintf(w, `{"data":[{"id":"1","attributes":{"billing_reason":"renewal","status":"paid","total":11000,"tax":1000,"currency":"USD","created_at":%q}}],`+page+`}`, billed)
		default:
			_, _ = w.Write([]byte(`{"data":[],` + page + `}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// newFakeDodo answers like Dodo Payments (/brands, /discounts, /subscriptions,
// /payments, /payments/{id}, /refunds) with the same subscription and payment.
func newFakeDodo(t *testing.T) *fakeKeyProvider {
	t.Helper()
	f := &fakeKeyProvider{goodKey: "dodo_live_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	now := time.Now().UTC()
	started := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -4, 3).Format(time.RFC3339)
	billed := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 3).Format(time.RFC3339)
	nextBill := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 3).Format(time.RFC3339)
	business := "bus_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.goodKey {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED"}`))
			return
		}
		f.bearer.Store(r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/brands":
			_, _ = fmt.Fprintf(w, `{"items":[{"brand_id":"brd_1","business_id":%q,"name":"Keyed"}]}`, business)
		case "/subscriptions":
			f.calls.Add(1)
			_, _ = fmt.Fprintf(w, `{"items":[{"subscription_id":"sub_1","status":"active","recurring_pre_tax_amount":10000,"currency":"USD",
			  "created_at":%q,"next_billing_date":%q,"payment_frequency_interval":"Month","payment_frequency_count":1,
			  "trial_period_days":0,"quantity":1,"customer":{"customer_id":"cus_1"},"discounts":[]}]}`, started, nextBill)
		case "/payments":
			_, _ = fmt.Fprintf(w, `{"items":[{"payment_id":"pay_1","total_amount":11000,"currency":"USD","status":"succeeded","created_at":%q}]}`, billed)
		case "/payments/pay_1":
			_, _ = fmt.Fprintf(w, `{"payment_id":"pay_1","total_amount":11000,"tax":1000,"currency":"USD","status":"succeeded","created_at":%q}`, billed)
		default:
			_, _ = w.Write([]byte(`{"items":[]}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// newFakeStripeKey answers like Stripe to a restricted key: the lists work, and
// /account is refused with a message that names the account.
func newFakeStripeKey(t *testing.T) *fakeKeyProvider {
	t.Helper()
	f := &fakeKeyProvider{goodKey: "rk_live_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	account := "acct_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	started, billed := first.AddDate(0, -4, 3).Unix(), first.AddDate(0, -1, 3).Unix()
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/oauth/") {
			t.Errorf("a key link called %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+f.goodKey {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid API Key provided","type":"invalid_request_error"}}`))
			return
		}
		f.bearer.Store(r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/subscriptions":
			f.calls.Add(1)
			_, _ = fmt.Fprintf(w, `{"has_more":false,"data":[{"id":"sub_1","customer":"cus_1","status":"active","currency":"usd","start_date":%d,
			  "items":{"data":[{"quantity":1,"price":{"unit_amount":10000,"recurring":{"interval":"month","interval_count":1}}}]}}]}`, started)
		case "/invoices":
			_, _ = fmt.Fprintf(w, `{"has_more":false,"data":[{"id":"in_1","status":"paid","amount_paid":10000,"currency":"usd","created":%d}]}`, billed)
		case "/account":
			w.WriteHeader(403)
			_, _ = fmt.Fprintf(w, `{"error":{"message":"The provided key does not have the required permissions for this endpoint on account '%s'."}}`, account)
		default:
			_, _ = w.Write([]byte(`{"has_more":false,"data":[]}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// stripeKeyClient reads from the fake, with Connect OAuth not configured, as in production.
func stripeKeyClient(f *fakeKeyProvider) *stripeconnect.Client {
	return stripeconnect.New(func() stripeconnect.Config {
		return stripeconnect.Config{APIBase: f.srv.URL, ConnectBase: f.srv.URL}
	})
}

func TestAPIKeyConnectorsImportAndDisconnect(t *testing.T) {
	for _, kind := range []string{"stripe", "paddle", "lemon_squeezy", "dodo_payments"} {
		t.Run(kind, func(t *testing.T) {
			pool := newTestPool(t)
			ctx := context.Background()
			var fake *fakeKeyProvider
			svc := newRevenueTest(t, pool, newFakeConnect(t))
			switch kind {
			case "stripe":
				fake = newFakeStripeKey(t)
				svc.WithClient(stripeKeyClient(fake))
			case "paddle":
				fake = newFakePaddle(t)
				svc.WithAPIKeyProviders(fake.srv.URL, "", "")
			case "lemon_squeezy":
				fake = newFakeLemon(t)
				svc.WithAPIKeyProviders("", fake.srv.URL, "")
			default:
				fake = newFakeDodo(t)
				svc.WithAPIKeyProviders("", "", fake.srv.URL)
			}
			studio := NewStudioService(pool)
			seller, other := newUser(t, pool, "Seller"), newUser(t, pool, "Other")
			cleanupUsers(t, pool, seller, other)
			product := newPostRevenueProduct(t, pool, studio, seller, "Keyed")
			product2 := newPostRevenueProduct(t, pool, studio, seller, "Keyed two")

			if err := svc.ConnectAPIKey(ctx, other, product, kind, fake.goodKey); err == nil {
				t.Fatal("non-owner connected")
			} else {
				wantCode(t, err, "NOT_FOUND")
			}
			if err := svc.ConnectAPIKey(ctx, seller, product, kind, "not-the-key"); err == nil {
				t.Fatal("bad key accepted")
			} else {
				wantCode(t, err, "INVALID_API_KEY")
				if strings.Contains(err.Error(), "not-the-key") {
					t.Fatal("error echoes the key")
				}
			}
			if err := svc.ConnectAPIKey(ctx, seller, product, "plausible", fake.goodKey); err == nil {
				t.Fatal("plausible accepted a revenue key")
			}
			if src, err := repos.RevenueSource(ctx, pool, product, kind); err == nil && src.TokenEnc != "" {
				t.Fatalf("a rejected key was stored: %+v", src)
			}

			if err := svc.ConnectAPIKey(ctx, seller, product, kind, "  "+fake.goodKey+"\n"); err != nil {
				t.Fatal(err)
			}
			src, err := repos.RevenueSource(ctx, pool, product, kind)
			if err != nil || src.TokenEnc == "" || strings.Contains(src.TokenEnc, fake.goodKey) {
				t.Fatalf("source = %+v err = %v (key must be stored sealed)", src, err)
			}
			if strings.Contains(src.ExternalRef, fake.goodKey) {
				t.Fatal("external ref contains the key")
			}
			// One account backs one product.
			if err := svc.ConnectAPIKey(ctx, seller, product2, kind, fake.goodKey); err == nil {
				t.Fatal("account linked twice")
			} else {
				wantCode(t, err, "SOURCE_ALREADY_LINKED")
			}

			if n := svc.SyncDue(ctx); n < 1 {
				t.Fatalf("synced %d", n)
			}
			if b, _ := fake.bearer.Load().(string); b != "Bearer "+fake.goodKey {
				t.Fatalf("import used %q", b)
			}
			var months int
			var mrr int64
			if err := pool.QueryRow(ctx, `SELECT count(*)::int, max(mrr_cents) FROM product_metrics WHERE product_id = $1 AND source = $2`, product, kind).Scan(&months, &mrr); err != nil {
				t.Fatal(err)
			}
			if months != 25 || mrr != 10000 {
				t.Fatalf("months = %d mrr = %d", months, mrr)
			}
			var rev int64
			if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(revenue_cents), 0) FROM product_metrics WHERE product_id = $1 AND source = $2`, product, kind).Scan(&rev); err != nil {
				t.Fatal(err)
			}
			if rev != 10000 { // 110.00 paid less 10.00 tax
				t.Fatalf("revenue = %d, want 10000 net of tax", rev)
			}
			var detail string
			if err := pool.QueryRow(ctx, `SELECT detail FROM product_verifications WHERE product_id = $1 AND kind = 'revenue' AND status = 'passed'`, product).Scan(&detail); err != nil || detail != kind {
				t.Fatalf("verification = %q %v", detail, err)
			}
			p, err := studio.Product(ctx, seller, product)
			if err != nil || !p.RevenueVerified {
				t.Fatalf("product verified=%v err=%v", p.RevenueVerified, err)
			}
			for _, it := range p.Readiness {
				if it.Key == "verify_revenue" && !strings.Contains(it.Detail, sourceName(kind)) {
					t.Fatalf("readiness detail = %q", it.Detail)
				}
			}

			// Disconnect wipes the key and keeps stamped history.
			if err := svc.DisconnectAPIKey(ctx, other, product, kind); err == nil {
				t.Fatal("non-owner disconnected")
			}
			if err := svc.DisconnectAPIKey(ctx, seller, product, kind); err != nil {
				t.Fatal(err)
			}
			src, _ = repos.RevenueSource(ctx, pool, product, kind)
			if src.TokenEnc != "" || src.DisconnectedAt == nil {
				t.Fatalf("after disconnect = %+v", src)
			}
			var stamped, left int
			_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE source_disconnected_at IS NOT NULL)::int, count(*)::int FROM product_metrics WHERE product_id = $1`, product).Scan(&stamped, &left)
			if left != 24 || stamped != 24 {
				t.Fatalf("%d rows, %d stamped", left, stamped)
			}
			if err := svc.DisconnectAPIKey(ctx, seller, product, kind); err == nil {
				t.Fatal("disconnected twice")
			}
		})
	}
}

func TestAPIKeyRevokedOnSyncDisconnects(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakePaddle(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)).WithAPIKeyProviders(fake.srv.URL, "", "")
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "Revoked key")
	if err := svc.ConnectAPIKey(ctx, seller, product, "paddle", fake.goodKey); err != nil {
		t.Fatal(err)
	}
	fake.goodKey = "something-else" // the seller deleted the key on Paddle
	svc.SyncDue(ctx)
	src, _ := repos.RevenueSource(ctx, pool, product, "paddle")
	if src.DisconnectedAt == nil || src.TokenEnc != "" {
		t.Fatalf("revoked key kept: %+v", src)
	}
}

func TestPaddleSandboxKeyRefused(t *testing.T) {
	pool := newTestPool(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)) // default (live) base
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "Sandbox")
	err := svc.ConnectAPIKey(context.Background(), seller, product, "paddle", "pdl_sdbx_apikey_abc")
	if err == nil {
		t.Fatal("sandbox key accepted")
	}
	wantCode(t, err, "INVALID_API_KEY")
}

func TestDodoTestModeKeyRefused(t *testing.T) {
	pool := newTestPool(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)) // default (live) base
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "Dodo test mode")
	err := svc.ConnectAPIKey(context.Background(), seller, product, "dodo_payments", "dodo_test_abc123")
	if err == nil {
		t.Fatal("test-mode key accepted")
	}
	wantCode(t, err, "INVALID_API_KEY")
	if !strings.Contains(err.Error(), "test-mode") {
		t.Fatalf("err = %v", err)
	}
}

func TestDodoRevokedOnSyncDisconnects(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakeDodo(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)).WithAPIKeyProviders("", "", fake.srv.URL)
	studio := NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, studio, seller, "Dodo revoked key")
	if err := svc.ConnectAPIKey(ctx, seller, product, "dodo_payments", fake.goodKey); err != nil {
		t.Fatal(err)
	}
	fake.goodKey = "dodo_live_deleted" // the seller deleted the key in Dodo
	svc.SyncDue(ctx)
	src, _ := repos.RevenueSource(ctx, pool, product, "dodo_payments")
	if src.DisconnectedAt == nil || src.TokenEnc != "" {
		t.Fatalf("revoked key kept: %+v", src)
	}
}

// An OAuth deauthorization for the same account must not end a link that reads
// with a pasted key; Stripe refusing the key does.
func TestStripeKeyLinkIgnoresDeauthorizeWebhook(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakeStripeKey(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)).WithClient(stripeKeyClient(fake))
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, NewStudioService(pool), seller, "Stripe key")
	if err := svc.ConnectAPIKey(ctx, seller, product, "stripe", fake.goodKey); err != nil {
		t.Fatal(err)
	}
	src, err := repos.RevenueSource(ctx, pool, product, "stripe")
	if err != nil || !strings.HasPrefix(src.ExternalRef, "acct_") {
		t.Fatalf("source = %+v err = %v, want the account id", src, err)
	}
	body := fmt.Sprintf(`{"type":"account.application.deauthorized","account":%q}`, src.ExternalRef)
	if err := svc.HandleConnectWebhook(ctx, []byte(body), ""); err != nil {
		t.Fatal(err)
	}
	if src, _ = repos.RevenueSource(ctx, pool, product, "stripe"); src.DisconnectedAt != nil || src.TokenEnc == "" {
		t.Fatalf("webhook ended a key link: %+v", src)
	}
	fake.goodKey = "rk_live_deleted" // the seller deleted the key in Stripe
	svc.SyncDue(ctx)
	if src, _ = repos.RevenueSource(ctx, pool, product, "stripe"); src.DisconnectedAt == nil || src.TokenEnc != "" {
		t.Fatalf("revoked key kept: %+v", src)
	}
}

func TestStripeKeyRefusals(t *testing.T) {
	pool := newTestPool(t)
	fake := newFakeStripeKey(t)
	svc := newRevenueTest(t, pool, newFakeConnect(t)).WithClient(stripeKeyClient(fake))
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := newPostRevenueProduct(t, pool, NewStudioService(pool), seller, "Refused keys")
	for key, want := range map[string]string{
		"sk_live_abc": "full access", "rk_test_abc": "test-mode", "sk_test_abc": "test-mode", "pk_live_abc": "didn't accept",
	} {
		err := svc.ConnectAPIKey(context.Background(), seller, product, "stripe", key)
		if err == nil {
			t.Fatalf("%s accepted", key)
		}
		wantCode(t, err, "INVALID_API_KEY")
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", key, err, want)
		}
	}
}

func TestStripeRevokeHint(t *testing.T) {
	if h := revokeHint("stripe", true); !strings.Contains(h, "delete the key") {
		t.Fatalf("key hint = %q", h)
	}
	if h := revokeHint("stripe", false); !strings.Contains(h, "Connected apps") {
		t.Fatalf("OAuth hint = %q", h)
	}
}
