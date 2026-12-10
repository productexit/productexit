package dodopayments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/revenue"
)

const testKey = "dodo_live_secret123"

func fastClient(base string) *Client {
	c := New(base)
	c.sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	c.pace = 0
	return c
}

func TestValidate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/brands" {
			http.NotFound(w, r)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer " + testKey:
			_, _ = w.Write([]byte(`{"items":[{"brand_id":"br_1","business_id":"bus_42"}]}`))
		case "Bearer empty":
			_, _ = w.Write([]byte(`{"items":[]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	c := fastClient(srv.URL)
	ref, err := c.Validate(context.Background(), testKey)
	if err != nil || ref != "business_bus_42" {
		t.Fatalf("ref=%q err=%v", ref, err)
	}
	_, err = c.Validate(context.Background(), "bad")
	if !errors.Is(err, revenue.ErrRevoked) || !errors.Is(err, revenue.ErrInvalidKey) {
		t.Fatalf("401 err = %v", err)
	}
	if _, err := c.Validate(context.Background(), "empty"); err == nil {
		t.Fatal("no brands accepted")
	}
}

func TestValidateRefusesTestKeyOnLive(t *testing.T) {
	_, err := New("").Validate(context.Background(), "dodo_test_abc")
	if !errors.Is(err, ErrTestKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestErrorsRedactKey(t *testing.T) {
	c := fastClient("http://127.0.0.1:1")
	key := "dodo_live_" + strings.Repeat("x", 20)
	_, err := c.Validate(context.Background(), key)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("key leaked: %v", err)
	}
	if got := redact(fmt.Errorf("GET ?k=%s failed", key), key).Error(); strings.Contains(got, key) {
		t.Fatalf("redact = %q", got)
	}
}

func TestRetries429(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"items":[{"business_id":"b"}]}`))
	}))
	defer srv.Close()
	c := fastClient(srv.URL)
	var slept []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	if _, err := c.Validate(context.Background(), testKey); err != nil {
		t.Fatal(err)
	}
	if len(slept) != 2 || slept[0] != 2*time.Second {
		t.Fatalf("slept = %v", slept)
	}

	calls.Store(-100)
	if _, err := c.Validate(context.Background(), testKey); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected 429 error, got %v", err)
	}
}

func TestPagination(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages = append(pages, r.URL.Query().Get("page_number"))
		n, _ := strconv.Atoi(r.URL.Query().Get("page_number"))
		count := 100
		if n == 2 {
			count = 3
		}
		items := make([]string, count)
		for i := range items {
			items[i] = `{}`
		}
		_, _ = w.Write([]byte(`{"items":[` + strings.Join(items, ",") + `]}`))
	}))
	defer srv.Close()
	got := 0
	if err := fastClient(srv.URL).list(context.Background(), testKey, "/x", nil, func(json.RawMessage) { got++ }); err != nil {
		t.Fatal(err)
	}
	if got != 203 || strings.Join(pages, ",") != "0,1,2" {
		t.Fatalf("got %d items over pages %v", got, pages)
	}
}

func TestMapSubscription(t *testing.T) {
	five := 5
	discounts := map[string]Discount{
		"d_pct":  {ID: "d_pct", Type: "percentage", Amount: 2000},
		"d_flat": {ID: "d_flat", Type: "flat", Amount: 500, SubscriptionCycles: &five},
	}
	sub := func(extra string) json.RawMessage {
		return json.RawMessage(`{"subscription_id":"sub_1","recurring_pre_tax_amount":2900,"currency":"usd",
		  "created_at":"2025-01-05T00:00:00Z","next_billing_date":"2025-07-05T00:00:00Z","previous_billing_date":"2025-06-05T00:00:00Z",
		  "payment_frequency_interval":"Month","payment_frequency_count":1,"quantity":3,"customer":{"customer_id":"cus_1"}` + extra + `}`)
	}

	s, ok, missing := MapSubscription(sub(`,"status":"active","trial_period_days":14`), discounts)
	if !ok || missing || s.Currency != "USD" || s.CustomerID != "cus_1" || s.End != nil || s.Incomplete {
		t.Fatalf("active = %+v ok=%v", s, ok)
	}
	if it := s.Items[0]; it.UnitAmount != 2900 || it.Quantity != 1 || it.Interval != revenue.IntervalMonth || it.IntervalCount != 1 {
		t.Fatalf("item = %+v", it)
	}
	if s.TrialEnd == nil || s.TrialEnd.Day() != 19 {
		t.Fatalf("trial = %v", s.TrialEnd)
	}

	s, _, _ = MapSubscription(sub(`,"status":"cancelled","cancelled_at":"2025-05-01T00:00:00Z"`), discounts)
	if s.End == nil || s.End.Month() != 5 {
		t.Fatalf("cancelled end = %v", s.End)
	}
	s, _, _ = MapSubscription(sub(`,"status":"expired"`), discounts)
	if s.End == nil || s.End.Month() != 6 {
		t.Fatalf("expired end = %v", s.End)
	}
	s, _, _ = MapSubscription(sub(`,"status":"on_hold","paused_at":"2025-04-01T00:00:00Z"`), discounts)
	if s.End == nil || s.End.Month() != 4 {
		t.Fatalf("on_hold end = %v", s.End)
	}
	s, _, _ = MapSubscription(sub(`,"status":"past_due"`), discounts)
	if s.End != nil {
		t.Fatal("past_due should still run")
	}
	for _, st := range []string{"pending", "failed"} {
		s, ok, _ = MapSubscription(sub(`,"status":"`+st+`"`), discounts)
		if !ok || !s.Incomplete {
			t.Fatalf("%s not incomplete", st)
		}
	}
	if _, ok, _ := MapSubscription(json.RawMessage(`{"subscription_id":"x","created_at":"2025-01-05T00:00:00Z","payment_frequency_interval":"Fortnight"}`), nil); ok {
		t.Fatal("unknown interval mapped")
	}

	s, _, _ = MapSubscription(json.RawMessage(`{"subscription_id":"y","status":"active","recurring_pre_tax_amount":12000,"currency":"eur",
	  "created_at":"2025-01-05T00:00:00Z","payment_frequency_interval":"Year","payment_frequency_count":1}`), nil)
	if s.Items[0].Interval != revenue.IntervalYear {
		t.Fatalf("year interval = %+v", s.Items[0])
	}

	s, _, missing = MapSubscription(sub(`,"status":"active","discounts":[{"discount_id":"d_pct","discount_cycles_remaining":null}]`), discounts)
	if missing || s.Discount == nil || s.Discount.PercentOff != 20 || s.Discount.End != nil {
		t.Fatalf("pct discount = %+v", s.Discount)
	}
	s, _, _ = MapSubscription(sub(`,"status":"active","discounts":[{"discount_id":"d_flat","discount_cycles_remaining":2}]`), discounts)
	if s.Discount == nil || s.Discount.AmountOff != 500 || s.Discount.End == nil || s.Discount.End.Month() != 9 {
		t.Fatalf("flat discount = %+v", s.Discount)
	}
	s, ok, missing = MapSubscription(sub(`,"status":"active","discounts":[{"discount_id":"gone"}]`), discounts)
	if !ok || !missing || s.Discount != nil {
		t.Fatalf("missing discount: ok=%v missing=%v d=%+v", ok, missing, s.Discount)
	}
}

func TestMapPaymentAndRefund(t *testing.T) {
	p, ok := MapPayment(json.RawMessage(`{"status":"succeeded","total_amount":1200,"tax":200,"currency":"usd","created_at":"2025-02-01T00:00:00Z"}`))
	if !ok || p.Payment.Cents != 1000 || p.Gross != 1200 || p.Payment.Currency != "USD" || p.Payment.Refund {
		t.Fatalf("payment = %+v", p)
	}
	if _, ok := MapPayment(json.RawMessage(`{"status":"failed","total_amount":1200,"created_at":"2025-02-01T00:00:00Z"}`)); ok {
		t.Fatal("failed payment mapped")
	}
	ratios := TaxRatios{byPayment: map[string]*big.Rat{"pay_1": big.NewRat(5, 6)}, byCurrency: map[string]*big.Rat{}}
	r, ok := MapRefund(json.RawMessage(`{"payment_id":"pay_1","amount":600,"currency":"usd","status":"succeeded","created_at":"2025-03-01T00:00:00Z"}`), ratios)
	if !ok || !r.Refund || r.Cents != 500 {
		t.Fatalf("refund = %+v", r)
	}
	if _, ok := MapRefund(json.RawMessage(`{"payment_id":"pay_1","amount":600,"status":"pending","created_at":"2025-03-01T00:00:00Z"}`), ratios); ok {
		t.Fatal("pending refund mapped")
	}
}

// fakeDodo serves one account. payments is the list; each has a detail with tax.
type fakeDodo struct {
	discountsForbidden bool
	payments           []string // payment ids, newest first
	detailCalls        atomic.Int32
}

func (f *fakeDodo) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		page := r.URL.Query().Get("page_number")
		empty := func() { _, _ = w.Write([]byte(`{"items":[]}`)) }
		switch {
		case r.URL.Path == "/discounts":
			if f.discountsForbidden {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"items":[{"discount_id":"d1","type":"percentage","amount":5000,"subscription_cycles":null}]}`))
		case r.URL.Path == "/subscriptions":
			if page != "0" {
				empty()
				return
			}
			_, _ = w.Write([]byte(`{"items":[
			  {"subscription_id":"s1","status":"active","recurring_pre_tax_amount":10000,"currency":"USD","created_at":"2025-01-01T00:00:00Z",
			   "next_billing_date":"2025-07-01T00:00:00Z","payment_frequency_interval":"Month","payment_frequency_count":1,"customer":{"customer_id":"c1"},
			   "discounts":[{"discount_id":"d1","discount_cycles_remaining":null}]},
			  {"subscription_id":"s2","status":"active","recurring_pre_tax_amount":12000,"currency":"USD","created_at":"2025-01-01T00:00:00Z",
			   "payment_frequency_interval":"Year","payment_frequency_count":1,"customer":{"customer_id":"c2"}}]}`))
		case r.URL.Path == "/payments":
			if r.URL.Query().Get("status") != "succeeded" || r.URL.Query().Get("created_at_gte") == "" {
				t.Errorf("payments query = %v", r.URL.RawQuery)
			}
			if page != "0" {
				empty()
				return
			}
			items := []string{}
			for i, id := range f.payments {
				items = append(items, fmt.Sprintf(`{"payment_id":%q,"status":"succeeded","total_amount":1200,"currency":"USD","created_at":"2025-06-%02dT00:00:00Z"}`, id, 28-i))
			}
			_, _ = w.Write([]byte(`{"items":[` + strings.Join(items, ",") + `]}`))
		case strings.HasPrefix(r.URL.Path, "/payments/"):
			f.detailCalls.Add(1)
			_, _ = fmt.Fprintf(w, `{"payment_id":%q,"status":"succeeded","total_amount":1200,"tax":200,"currency":"USD","created_at":"2025-06-01T00:00:00Z"}`, strings.TrimPrefix(r.URL.Path, "/payments/"))
		case r.URL.Path == "/refunds":
			if page != "0" {
				empty()
				return
			}
			_, _ = w.Write([]byte(`{"items":[{"refund_id":"r1","payment_id":"p0","amount":600,"currency":"USD","status":"succeeded","created_at":"2025-06-20T00:00:00Z"},
			  {"refund_id":"r2","payment_id":"p0","amount":600,"currency":"USD","status":"failed","created_at":"2025-06-20T00:00:00Z"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func TestFetchNetsTaxAndRefunds(t *testing.T) {
	f := &fakeDodo{payments: []string{"p0", "p1"}}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	k := NewConnector(fastClient(srv.URL), testKey, "USD", nil)
	since := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	snap, warnings, err := k.Fetch(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Subscriptions) != 2 || snap.Subscriptions[0].Discount == nil || snap.Subscriptions[0].Discount.PercentOff != 50 {
		t.Fatalf("subs = %+v", snap.Subscriptions)
	}
	var in, out int64
	for _, p := range snap.Payments {
		if p.Refund {
			out += p.Cents
		} else {
			in += p.Cents
		}
	}
	if in != 2000 || out != 500 {
		t.Fatalf("in=%d out=%d payments=%+v", in, out, snap.Payments)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "Revenue is exact") {
		t.Fatalf("warnings = %v", warnings)
	}

	k.now = func() time.Time { return time.Date(2025, 6, 30, 0, 0, 0, 0, time.UTC) }
	res, err := k.Compute(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	last := res.Months[len(res.Months)-1]
	// s1: 100.00 at 50% off = 50.00; s2: 120.00/yr = 10.00/mo.
	if last.MRRCents != 6000 || last.RevenueCents != 1500 {
		t.Fatalf("last month = %+v", last)
	}
}

func TestFetchDiscountsForbidden(t *testing.T) {
	f := &fakeDodo{discountsForbidden: true}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	snap, warnings, err := NewConnector(fastClient(srv.URL), testKey, "USD", nil).Fetch(context.Background(), time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Subscriptions[0].Discount != nil {
		t.Fatal("discount applied without discount access")
	}
	if len(warnings) != 2 || !strings.Contains(warnings[1], "can't read discounts") {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestFetchSubscriptionsForbiddenFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/discounts" {
			_, _ = w.Write([]byte(`{"items":[]}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	_, _, err := NewConnector(fastClient(srv.URL), testKey, "USD", nil).Fetch(context.Background(), time.Now())
	if !errors.Is(err, revenue.ErrRevoked) {
		t.Fatalf("err = %v", err)
	}
}

func TestDetailCapEstimatesOlderPayments(t *testing.T) {
	f := &fakeDodo{payments: []string{"p0", "p1", "p2", "p3", "p4"}}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	c := fastClient(srv.URL)
	c.maxDetail = 2
	var paced int
	c.sleep = func(context.Context, time.Duration) error { paced++; return nil }
	snap, warnings, err := NewConnector(c, testKey, "USD", nil).Fetch(context.Background(), time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.detailCalls.Load(); got != 2 {
		t.Fatalf("detail calls = %d", got)
	}
	if paced != 1 {
		t.Fatalf("paced %d times", paced)
	}
	var in int64
	for _, p := range snap.Payments {
		if !p.Refund {
			in += p.Cents
		}
	}
	// Every payment is 1200 gross with 200 tax: 2 exact plus 3 estimated at 5/6.
	if in != 5000 {
		t.Fatalf("revenue = %d", in)
	}
	if !strings.Contains(warnings[0], "estimated net of tax") {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestConnectorKind(t *testing.T) {
	k := NewConnector(New(""), testKey, "USD", nil)
	if k.Kind() != Kind || k.AuthorizeURL("x") != "" {
		t.Fatal("kind/authorize")
	}
}
