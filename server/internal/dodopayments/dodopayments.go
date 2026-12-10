// Package dodopayments reads a seller's Dodo Payments account with a read-only
// API key and maps it into revenue.Snapshot. It never writes to the account.
package dodopayments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/productexit/productexit/server/internal/revenue"
)

// Kind is the product_sources kind of a Dodo Payments link.
const Kind = "dodo_payments"

const (
	liveBase = "https://live.dodopayments.com"
	pageSize = 100
	maxPages = 400

	// maxPaymentDetails bounds the per-payment detail calls (the list has no
	// tax). At the default pace that is about 12.5 minutes, well inside the
	// importer's 20-minute lease. Older payments use the observed tax ratio.
	maxPaymentDetails = 3000
	// detailPace keeps detail calls under Dodo's default 240 requests a minute.
	detailPace = 250 * time.Millisecond

	max429Retries = 5
	maxRetryAfter = 60 * time.Second
)

// ErrTestKey means a test-mode key was given with no base URL override: test
// data must never verify a real listing.
var ErrTestKey = errors.New("dodo payments test-mode key")

// errForbidden marks a 403, so an optional read (discounts) can be skipped.
var errForbidden = errors.New("dodo payments forbidden")

// Client talks to Dodo Payments. Safe for concurrent use.
type Client struct {
	base      string // override; empty = live API
	http      *http.Client
	sleep     func(context.Context, time.Duration) error
	pace      time.Duration
	maxDetail int
}

// New builds a Client. base is only set in tests.
func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(strings.TrimSpace(base), "/"),
		http: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		sleep:     sleepCtx,
		pace:      detailPace,
		maxDetail: maxPaymentDetails,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Client) baseFor(key string) (string, error) {
	if c.base != "" {
		return c.base, nil
	}
	if strings.HasPrefix(key, "dodo_test_") {
		return "", ErrTestKey
	}
	return liveBase, nil
}

// Validate checks the key and returns a stable reference for the account (the
// Dodo business id behind its brands).
func (c *Client) Validate(ctx context.Context, key string) (string, error) {
	if _, err := c.baseFor(key); err != nil {
		return "", err
	}
	var out struct {
		Items []struct {
			BusinessID string `json:"business_id"`
		} `json:"items"`
	}
	if err := c.do(ctx, key, "/brands", nil, &out); err != nil {
		return "", err
	}
	if len(out.Items) == 0 || strings.TrimSpace(out.Items[0].BusinessID) == "" {
		return "", errors.New("dodo payments returned no business id")
	}
	return "business_" + out.Items[0].BusinessID, nil
}

func (c *Client) do(ctx context.Context, key, path string, q url.Values, dst any) error {
	base, err := c.baseFor(key)
	if err != nil {
		return err
	}
	u := base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Accept", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			return redact(err, key)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if err != nil {
			return redact(err, key)
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			if attempt >= max429Retries {
				return errors.New("dodo payments status 429: rate limited")
			}
			if err := c.sleep(ctx, retryAfter(resp.Header.Get("Retry-After"))); err != nil {
				return err
			}
			continue
		case resp.StatusCode == http.StatusForbidden:
			return fmt.Errorf("%w: %w: %w: dodo payments status 403", errForbidden, revenue.ErrRevoked, revenue.ErrInvalidKey)
		case resp.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("%w: %w: dodo payments status 401", revenue.ErrRevoked, revenue.ErrInvalidKey)
		case resp.StatusCode/100 != 2:
			return fmt.Errorf("dodo payments status %d", resp.StatusCode)
		}
		if dst == nil {
			return nil
		}
		return json.Unmarshal(raw, dst)
	}
}

func retryAfter(h string) time.Duration {
	d := time.Second
	if n, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && n > 0 {
		d = time.Duration(n) * time.Second
	}
	return min(d, maxRetryAfter)
}

// redact keeps the key out of errors that echo the request.
func redact(err error, key string) error {
	return errors.New(strings.ReplaceAll(err.Error(), key, "[redacted]"))
}

// list pages through a list endpoint (0-based page_number, items envelope).
func (c *Client) list(ctx context.Context, key, path string, q url.Values, each func(json.RawMessage)) error {
	for page := 0; page < maxPages; page++ {
		pq := url.Values{}
		for k, v := range q {
			pq[k] = append([]string(nil), v...)
		}
		pq.Set("page_size", strconv.Itoa(pageSize))
		pq.Set("page_number", strconv.Itoa(page))
		var out struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := c.do(ctx, key, path, pq, &out); err != nil {
			return err
		}
		for _, it := range out.Items {
			each(it)
		}
		if len(out.Items) < pageSize {
			return nil
		}
	}
	return fmt.Errorf("dodo payments %s: too many pages", path)
}

// Connector reads one seller's Dodo Payments account. It implements revenue.Connector.
type Connector struct {
	client   *Client
	key      string
	currency string
	fx       revenue.FX
	now      func() time.Time
}

// NewConnector reads with the seller's API key and reports in currency.
func NewConnector(c *Client, apiKey, currency string, fx revenue.FX) *Connector {
	return &Connector{client: c, key: apiKey, currency: currency, fx: fx, now: time.Now}
}

// Kind implements revenue.Connector.
func (*Connector) Kind() string { return Kind }

// AuthorizeURL implements revenue.Connector: Dodo Payments uses an API key.
func (*Connector) AuthorizeURL(string) string { return "" }

// Sync implements revenue.Connector.
func (k *Connector) Sync(ctx context.Context, since time.Time) ([]revenue.MonthMetrics, error) {
	res, err := k.Compute(ctx, since)
	return res.Months, err
}

// Compute is Sync plus the warnings the importer stores for the seller.
func (k *Connector) Compute(ctx context.Context, since time.Time) (revenue.Result, error) {
	snap, warnings, err := k.Fetch(ctx, since)
	if err != nil {
		return revenue.Result{}, err
	}
	now := k.now()
	months := (now.Year()-since.Year())*12 + int(now.Month()-since.Month())
	if months < 1 {
		months = 1
	}
	res := revenue.Compute(snap, revenue.Options{Currency: k.currency, FX: k.fx, Now: now, Months: months})
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}

// Discount is a Dodo discount code, as listed by GET /discounts.
type Discount struct {
	ID                 string `json:"discount_id"`
	Type               string `json:"type"`   // percentage | flat
	Amount             int64  `json:"amount"` // basis points or minor units
	SubscriptionCycles *int   `json:"subscription_cycles"`
}

// Fetch downloads discounts, subscriptions, succeeded payments (with detail for
// tax) and succeeded refunds. The warnings explain what is approximate.
func (k *Connector) Fetch(ctx context.Context, since time.Time) (revenue.Snapshot, []string, error) {
	var snap revenue.Snapshot
	c := k.client
	warnings := []string{}

	discounts := map[string]Discount{}
	discountsReadable := true
	err := c.list(ctx, k.key, "/discounts", nil, func(raw json.RawMessage) {
		var d Discount
		if json.Unmarshal(raw, &d) == nil && d.ID != "" {
			discounts[d.ID] = d
		}
	})
	switch {
	case errors.Is(err, errForbidden):
		discountsReadable = false
		warnings = append(warnings, "The API key can't read discounts, so MRR is before discounts. Give the key Read access to Discounts to subtract them.")
	case err != nil:
		return snap, nil, err
	}

	unresolved := false
	if err := c.list(ctx, k.key, "/subscriptions", nil, func(raw json.RawMessage) {
		s, ok, missing := MapSubscription(raw, discounts)
		if ok {
			snap.Subscriptions = append(snap.Subscriptions, s)
		}
		if missing && discountsReadable {
			unresolved = true
		}
	}); err != nil {
		return snap, nil, err
	}
	if unresolved {
		warnings = append(warnings, "Some subscription discounts couldn't be found, so those subscriptions count at full price.")
	}

	payments, estimated, ratios, err := k.fetchPayments(ctx, since)
	if err != nil {
		return snap, nil, err
	}
	snap.Payments = append(snap.Payments, payments...)

	sinceQ := url.Values{"created_at_gte": {since.UTC().Format(time.RFC3339)}, "status": {"succeeded"}}
	if err := c.list(ctx, k.key, "/refunds", sinceQ, func(raw json.RawMessage) {
		if p, ok := MapRefund(raw, ratios); ok && !p.When.Before(since) {
			snap.Payments = append(snap.Payments, p)
		}
	}); err != nil {
		return snap, nil, err
	}

	note := "Dodo Payments gives no subscription history, so past MRR is rebuilt from today's subscriptions."
	if estimated {
		note += " Older revenue is estimated net of tax from the tax rate on recent payments."
	} else {
		note += " Revenue is exact."
	}
	warnings = append([]string{note}, warnings...)
	return snap, warnings, nil
}

type listedPayment struct {
	ID          string `json:"payment_id"`
	TotalAmount int64  `json:"total_amount"`
	Currency    string `json:"currency"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
}

// TaxRatios holds net/gross per payment id and per currency, for refunds and
// payments beyond the detail cap.
type TaxRatios struct {
	byPayment  map[string]*big.Rat
	byCurrency map[string]*big.Rat
}

func (r TaxRatios) forPayment(id, currency string) *big.Rat {
	if q, ok := r.byPayment[id]; ok {
		return q
	}
	if q, ok := r.byCurrency[currency]; ok {
		return q
	}
	return big.NewRat(1, 1)
}

// fetchPayments lists succeeded payments since `since` and nets out tax: the
// newest maxPaymentDetails exactly from their detail, the rest by the ratio
// observed per currency.
func (k *Connector) fetchPayments(ctx context.Context, since time.Time) ([]revenue.Payment, bool, TaxRatios, error) {
	c := k.client
	ratios := TaxRatios{byPayment: map[string]*big.Rat{}, byCurrency: map[string]*big.Rat{}}
	var listed []listedPayment
	q := url.Values{"created_at_gte": {since.UTC().Format(time.RFC3339)}, "status": {"succeeded"}}
	if err := c.list(ctx, k.key, "/payments", q, func(raw json.RawMessage) {
		var p listedPayment
		if json.Unmarshal(raw, &p) == nil && p.ID != "" && p.Status == "succeeded" {
			listed = append(listed, p)
		}
	}); err != nil {
		return nil, false, ratios, err
	}
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].CreatedAt > listed[j].CreatedAt })

	type sums struct{ net, gross int64 }
	perCur := map[string]*sums{}
	var out []revenue.Payment
	var rest []listedPayment
	for i, lp := range listed {
		if i >= c.maxDetail {
			rest = listed[i:]
			break
		}
		if i > 0 {
			if err := c.sleep(ctx, c.pace); err != nil {
				return nil, false, ratios, err
			}
		}
		var raw json.RawMessage
		if err := c.do(ctx, k.key, "/payments/"+url.PathEscape(lp.ID), nil, &raw); err != nil {
			return nil, false, ratios, err
		}
		p, ok := MapPayment(raw)
		if !ok {
			continue
		}
		if p.Gross > 0 {
			ratios.byPayment[lp.ID] = big.NewRat(p.Payment.Cents, p.Gross)
			s := perCur[p.Payment.Currency]
			if s == nil {
				s = &sums{}
				perCur[p.Payment.Currency] = s
			}
			s.net += p.Payment.Cents
			s.gross += p.Gross
		}
		if p.Payment.Cents > 0 && !p.Payment.When.Before(since) {
			out = append(out, p.Payment)
		}
	}
	for cur, s := range perCur {
		if s.gross > 0 {
			ratios.byCurrency[cur] = big.NewRat(s.net, s.gross)
		}
	}
	for _, lp := range rest {
		when := parseTime(lp.CreatedAt)
		if when == nil || when.Before(since) || lp.TotalAmount <= 0 {
			continue
		}
		cur := strings.ToUpper(lp.Currency)
		out = append(out, revenue.Payment{When: *when, Currency: cur, Cents: scale(lp.TotalAmount, ratios.forPayment(lp.ID, cur))})
	}
	return out, len(rest) > 0, ratios, nil
}

// scale multiplies cents by a ratio, rounding down.
func scale(cents int64, r *big.Rat) int64 {
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(cents), r)
	return new(big.Int).Quo(v.Num(), v.Denom()).Int64()
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.000000Z", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// interval maps Dodo's TimeInterval (Day, Week, Month, Year).
func interval(s string) string {
	switch strings.ToLower(s) {
	case "day":
		return revenue.IntervalDay
	case "week":
		return revenue.IntervalWeek
	case "month":
		return revenue.IntervalMonth
	case "year":
		return revenue.IntervalYear
	default:
		return ""
	}
}

func addInterval(t time.Time, iv string, n int) time.Time {
	switch iv {
	case revenue.IntervalDay:
		return t.AddDate(0, 0, n)
	case revenue.IntervalWeek:
		return t.AddDate(0, 0, 7*n)
	case revenue.IntervalMonth:
		return t.AddDate(0, n, 0)
	case revenue.IntervalYear:
		return t.AddDate(n, 0, 0)
	default:
		return t
	}
}

// MapSubscription converts a subscription. ok is false for ones to skip;
// missingDiscount is true when it names a discount not in discounts.
func MapSubscription(raw json.RawMessage, discounts map[string]Discount) (s revenue.Subscription, ok, missingDiscount bool) {
	var a struct {
		ID         string `json:"subscription_id"`
		Status     string `json:"status"`
		Amount     int64  `json:"recurring_pre_tax_amount"`
		Currency   string `json:"currency"`
		CreatedAt  string `json:"created_at"`
		Cancelled  string `json:"cancelled_at"`
		NextBill   string `json:"next_billing_date"`
		PrevBill   string `json:"previous_billing_date"`
		PausedAt   string `json:"paused_at"`
		Interval   string `json:"payment_frequency_interval"`
		Count      int    `json:"payment_frequency_count"`
		TrialDays  int    `json:"trial_period_days"`
		CustomerID string `json:"customer_id"`
		Customer   *struct {
			ID string `json:"customer_id"`
		} `json:"customer"`
		Discounts []struct {
			ID              string `json:"discount_id"`
			CyclesRemaining *int   `json:"discount_cycles_remaining"`
		} `json:"discounts"`
	}
	if json.Unmarshal(raw, &a) != nil || a.ID == "" {
		return s, false, false
	}
	created := parseTime(a.CreatedAt)
	iv := interval(a.Interval)
	if created == nil || iv == "" {
		return s, false, false
	}
	s = revenue.Subscription{ID: a.ID, Currency: strings.ToUpper(a.Currency), Start: *created, CustomerID: a.CustomerID}
	if a.Customer != nil && a.Customer.ID != "" {
		s.CustomerID = a.Customer.ID
	}
	count := max(a.Count, 1)
	// recurring_pre_tax_amount is what Dodo bills each cycle, quantity included,
	// so it is treated as the subscription's total (Quantity 1). The docs don't
	// say whether it is per unit; check against a multi-seat account.
	s.Items = []revenue.Item{{UnitAmount: a.Amount, Quantity: 1, Interval: iv, IntervalCount: count}}
	if a.TrialDays > 0 {
		end := created.AddDate(0, 0, a.TrialDays)
		s.TrialStart, s.TrialEnd = created, &end
	}
	switch a.Status {
	case "pending", "failed":
		s.Incomplete = true
	case "cancelled", "expired":
		s.End = parseTime(a.Cancelled)
		if s.End == nil {
			s.End = parseTime(a.PrevBill)
		}
		if s.End == nil {
			s.End = parseTime(a.NextBill)
		}
		if s.End == nil {
			s.End = created
		}
	case "paused", "on_hold":
		s.End = parseTime(a.PausedAt)
	}
	if len(a.Discounts) > 0 {
		ref := a.Discounts[0]
		d, found := discounts[ref.ID]
		if !found {
			return s, true, true
		}
		sd := &revenue.Discount{Start: *created}
		switch d.Type {
		case "percentage":
			sd.PercentOff = float64(d.Amount) / 100
		case "flat":
			sd.AmountOff = d.Amount
		default:
			return s, true, true
		}
		if ref.CyclesRemaining != nil {
			end := *created
			if nb := parseTime(a.NextBill); nb != nil {
				end = addInterval(*nb, iv, count**ref.CyclesRemaining)
			}
			sd.End = &end
		}
		s.Discount = sd
	}
	return s, true, false
}

// DetailedPayment is a payment net of tax plus its gross, for the tax ratio.
type DetailedPayment struct {
	Payment revenue.Payment
	Gross   int64
}

// MapPayment converts GET /payments/{id}: total_amount includes tax, so tax is
// subtracted. Refunds come from GET /refunds instead.
func MapPayment(raw json.RawMessage) (DetailedPayment, bool) {
	var a struct {
		Status    string `json:"status"`
		Total     int64  `json:"total_amount"`
		Tax       *int64 `json:"tax"`
		Currency  string `json:"currency"`
		CreatedAt string `json:"created_at"`
	}
	if json.Unmarshal(raw, &a) != nil || a.Status != "succeeded" {
		return DetailedPayment{}, false
	}
	when := parseTime(a.CreatedAt)
	if when == nil {
		return DetailedPayment{}, false
	}
	net := a.Total
	if a.Tax != nil {
		net -= *a.Tax
	}
	if net < 0 {
		net = 0
	}
	return DetailedPayment{
		Payment: revenue.Payment{When: *when, Currency: strings.ToUpper(a.Currency), Cents: net},
		Gross:   a.Total,
	}, true
}

// MapRefund converts a succeeded refund into money out, net of tax at the
// refunded payment's ratio (or its currency's) when known.
func MapRefund(raw json.RawMessage, ratios TaxRatios) (revenue.Payment, bool) {
	var a struct {
		PaymentID string `json:"payment_id"`
		Amount    *int64 `json:"amount"`
		Currency  string `json:"currency"`
		Status    string `json:"status"`
		CreatedAt string `json:"created_at"`
	}
	if json.Unmarshal(raw, &a) != nil || a.Status != "succeeded" || a.Amount == nil || *a.Amount <= 0 {
		return revenue.Payment{}, false
	}
	when := parseTime(a.CreatedAt)
	if when == nil {
		return revenue.Payment{}, false
	}
	cur := strings.ToUpper(a.Currency)
	cents := *a.Amount
	if ratios.byPayment != nil {
		cents = scale(cents, ratios.forPayment(a.PaymentID, cur))
	}
	return revenue.Payment{When: *when, Currency: cur, Cents: cents, Refund: true}, cents > 0
}
