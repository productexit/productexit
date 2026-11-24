package stripeconnect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/revenue"
)

const subFixture = `{
  "id": "sub_1", "customer": "cus_1", "status": "active", "currency": "eur",
  "start_date": 1735689600, "created": 1735689600, "ended_at": null, "canceled_at": null,
  "cancel_at_period_end": true,
  "items": {"data": [{"quantity": 2, "price": {"unit_amount": 6000, "recurring": {"interval": "year", "interval_count": 1}}}]},
  "discount": {"start": 1735689600, "end": null, "coupon": {"percent_off": 25, "amount_off": null, "duration": "forever"}}
}`

func TestMapSubscription(t *testing.T) {
	s, ok := MapSubscription([]byte(subFixture))
	if !ok {
		t.Fatal("not mapped")
	}
	if s.CustomerID != "cus_1" || s.Currency != "EUR" || s.End != nil {
		t.Fatalf("sub = %+v", s)
	}
	if len(s.Items) != 1 || s.Items[0].Quantity != 2 || s.Items[0].Interval != "year" {
		t.Fatalf("items = %+v", s.Items)
	}
	if s.Discount == nil || s.Discount.PercentOff != 25 || s.Discount.Once || s.Discount.End != nil {
		t.Fatalf("discount = %+v", s.Discount)
	}
	// 2 seats x 60.00 a year = 10.00 a month, 25% off = 7.50.
	res := revenue.Compute(revenue.Snapshot{Subscriptions: []revenue.Subscription{s}},
		revenue.Options{Currency: "EUR", Now: time.Date(2025, 6, 10, 0, 0, 0, 0, time.UTC), Months: 3})
	if got := res.Months[len(res.Months)-1].MRRCents; got != 750 {
		t.Fatalf("MRR = %d, want 750", got)
	}
}

func TestMapSubscriptionVariants(t *testing.T) {
	canceled := `{"id":"s","customer":"c","status":"canceled","currency":"usd","start_date":1700000000,"canceled_at":1710000000,"ended_at":1710000000,"items":{"data":[{"quantity":1,"price":{"unit_amount":100,"recurring":{"interval":"month","interval_count":1}}}]}}`
	s, ok := MapSubscription([]byte(canceled))
	if !ok || s.End == nil || s.End.Unix() != 1710000000 {
		t.Fatalf("canceled = %+v", s)
	}
	incomplete := `{"id":"s","customer":"c","status":"incomplete_expired","currency":"usd","start_date":1700000000,"items":{"data":[]}}`
	if s, _ := MapSubscription([]byte(incomplete)); !s.Incomplete {
		t.Fatal("incomplete not flagged")
	}
	oneOff := `{"id":"s","customer":"c","status":"active","currency":"usd","start_date":1700000000,"items":{"data":[{"quantity":1,"price":{"unit_amount":100,"recurring":null}}]}}`
	if s, _ := MapSubscription([]byte(oneOff)); len(s.Items) != 0 {
		t.Fatal("non-recurring price became an item")
	}
	if _, ok := MapSubscription([]byte(`{"id":""}`)); ok {
		t.Fatal("empty subscription mapped")
	}
}

func TestMapPayments(t *testing.T) {
	if p, ok := MapInvoice([]byte(`{"status":"paid","amount_paid":1500,"currency":"usd","created":1,"status_transitions":{"paid_at":1700000000}}`)); !ok || p.Cents != 1500 || p.When.Unix() != 1700000000 {
		t.Fatalf("invoice = %+v %v", p, ok)
	}
	if _, ok := MapInvoice([]byte(`{"status":"open","amount_paid":0,"currency":"usd","created":1}`)); ok {
		t.Fatal("open invoice mapped")
	}
	if _, ok := MapCharge([]byte(`{"paid":true,"status":"succeeded","invoice":"in_1","amount":500,"currency":"usd","created":1700000000}`)); ok {
		t.Fatal("invoice charge double counted")
	}
	if p, ok := MapCharge([]byte(`{"paid":true,"status":"succeeded","invoice":null,"amount":500,"currency":"usd","created":1700000000}`)); !ok || p.Cents != 500 {
		t.Fatalf("charge = %+v", p)
	}
	if p, ok := MapRefund([]byte(`{"status":"succeeded","amount":200,"currency":"usd","created":1700000000}`)); !ok || !p.Refund || p.Cents != 200 {
		t.Fatalf("refund = %+v", p)
	}
	if _, ok := MapRefund([]byte(`{"status":"failed","amount":200,"currency":"usd","created":1700000000}`)); ok {
		t.Fatal("failed refund mapped")
	}
}

func newTestClient(srv *httptest.Server) *Client {
	return New(func() Config {
		return Config{ClientID: "ca_test", SecretKey: "sk_test", APIBase: srv.URL + "/v1", ConnectBase: srv.URL, RedirectURI: "https://app.example/cb"}
	})
}

func TestAuthorizeURL(t *testing.T) {
	c := New(func() Config { return Config{ClientID: "ca_1", SecretKey: "sk", RedirectURI: "https://x/cb"} })
	raw, err := c.AuthorizeURL("st8")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	if u.Host != "connect.stripe.com" || q.Get("scope") != "read_only" || q.Get("state") != "st8" || q.Get("client_id") != "ca_1" {
		t.Fatalf("url = %s", raw)
	}
	if _, err := New(func() Config { return Config{} }).AuthorizeURL("x"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestExchangeAndDeauthorize(t *testing.T) {
	var deauth url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch r.URL.Path {
		case "/oauth/token":
			if r.Header.Get("Authorization") != "Bearer sk_test" || r.PostForm.Get("code") != "good" {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"sk_acct","stripe_user_id":"acct_1","livemode":false}`))
		case "/oauth/deauthorize":
			deauth = r.PostForm
			_, _ = w.Write([]byte(`{"stripe_user_id":"acct_1"}`))
		}
	}))
	defer srv.Close()
	c := newTestClient(srv)
	tok, err := c.Exchange(context.Background(), "good")
	if err != nil || tok.StripeUserID != "acct_1" || tok.AccessToken != "sk_acct" {
		t.Fatalf("token = %+v err = %v", tok, err)
	}
	var apiErr *APIError
	if _, err := c.Exchange(context.Background(), "bad"); !errors.As(err, &apiErr) || apiErr.Code != "invalid_grant" {
		t.Fatalf("err = %v", err)
	}
	if err := c.Deauthorize(context.Background(), "acct_1"); err != nil || deauth.Get("stripe_user_id") != "acct_1" || deauth.Get("client_id") != "ca_test" {
		t.Fatalf("deauth = %v err = %v", deauth, err)
	}
}

func TestSyncPagesAndComputes(t *testing.T) {
	now := time.Date(2025, 6, 20, 0, 0, 0, 0, time.UTC)
	subPage := func(after string) string {
		if after == "" {
			return `{"has_more":true,"data":[{"id":"sub_a","customer":"c1","status":"active","currency":"usd","start_date":1704067200,"items":{"data":[{"quantity":1,"price":{"unit_amount":4000,"recurring":{"interval":"month","interval_count":1}}}]}}]}`
		}
		return `{"has_more":false,"data":[{"id":"sub_b","customer":"c2","status":"trialing","currency":"usd","start_date":1750000000,"trial_start":1750000000,"trial_end":1760000000,"items":{"data":[{"quantity":1,"price":{"unit_amount":9900,"recurring":{"interval":"month","interval_count":1}}}]}}]}`
	}
	var sawAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = append(sawAuth, r.Header.Get("Authorization"))
		switch {
		case strings.HasSuffix(r.URL.Path, "/subscriptions"):
			_, _ = w.Write([]byte(subPage(r.URL.Query().Get("starting_after"))))
		case strings.HasSuffix(r.URL.Path, "/invoices"):
			_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"in_1","status":"paid","amount_paid":4000,"currency":"usd","created":1749000000,"status_transitions":{"paid_at":1749000000}}]}`))
		case strings.HasSuffix(r.URL.Path, "/charges"):
			_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"ch_1","paid":true,"status":"succeeded","invoice":null,"amount":1000,"currency":"usd","created":1749100000}]}`))
		default:
			_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"re_1","status":"succeeded","amount":500,"currency":"usd","created":1749200000}]}`))
		}
	}))
	defer srv.Close()
	k := NewConnector(newTestClient(srv), "sk_seller", "USD", nil)
	k.now = func() time.Time { return now }
	months, err := k.Sync(context.Background(), now.AddDate(0, -3, 0))
	if err != nil {
		t.Fatal(err)
	}
	last := months[len(months)-1]
	// The trial customer is not counted; only sub_a pays.
	if last.MRRCents != 4000 || last.PayingCustomers != 1 {
		t.Fatalf("last = %+v", last)
	}
	for _, a := range sawAuth {
		if a != "Bearer sk_seller" {
			t.Fatalf("auth = %q: must use the seller's token", a)
		}
	}
	var june revenue.MonthMetrics
	for _, m := range months {
		if m.Period.Month() == time.June {
			june = m
		}
	}
	if june.RevenueCents != 4000+1000-500 {
		t.Fatalf("june revenue = %d", june.RevenueCents)
	}
}

func TestRevokedToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"code":"authentication_required"}}`))
	}))
	defer srv.Close()
	k := NewConnector(newTestClient(srv), "dead", "USD", nil)
	if _, err := k.Sync(context.Background(), time.Now().AddDate(0, -2, 0)); !errors.Is(err, ErrRevoked) {
		t.Fatalf("err = %v", err)
	}
}
