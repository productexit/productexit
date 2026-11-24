// Package lemonsqueezy reads a seller's Lemon Squeezy account with a read-only
// API key and maps it into revenue.Snapshot. It never writes to the account.
package lemonsqueezy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/productexit/productexit/server/internal/revenue"
)

const (
	liveBase = "https://api.lemonsqueezy.com/v1"
	maxPages = 200
)

// Client talks to Lemon Squeezy. Safe for concurrent use.
type Client struct {
	base string
	http *http.Client
}

// New builds a Client. base is only set in tests.
func New(base string) *Client {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		b = liveBase
	}
	return &Client{base: b, http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Validate checks the key and returns a stable reference for the account (the
// Lemon Squeezy user id).
func (c *Client) Validate(ctx context.Context, key string) (string, error) {
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(ctx, key, "/users/me", nil, &out); err != nil {
		return "", err
	}
	if out.Data.ID == "" {
		return "", errors.New("lemon squeezy returned no user id")
	}
	return "user_" + out.Data.ID, nil
}

func (c *Client) do(ctx context.Context, key, path string, q url.Values, dst any) error {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/vnd.api+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), key, "[redacted]"))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), key, "[redacted]"))
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %w: lemon squeezy status %d", revenue.ErrRevoked, revenue.ErrInvalidKey, resp.StatusCode)
	case resp.StatusCode/100 != 2:
		return fmt.Errorf("lemon squeezy status %d", resp.StatusCode)
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

type resource struct {
	ID         string          `json:"id"`
	Attributes json.RawMessage `json:"attributes"`
}

// list pages through a JSON:API collection.
func (c *Client) list(ctx context.Context, key, path string, each func(resource)) error {
	for page := 1; page <= maxPages; page++ {
		var out struct {
			Data []resource `json:"data"`
			Meta struct {
				Page struct {
					LastPage int `json:"lastPage"`
				} `json:"page"`
			} `json:"meta"`
		}
		q := url.Values{"page[size]": {"100"}, "page[number]": {strconv.Itoa(page)}}
		if err := c.do(ctx, key, path, q, &out); err != nil {
			return err
		}
		for _, r := range out.Data {
			each(r)
		}
		if page >= out.Meta.Page.LastPage || len(out.Data) == 0 {
			return nil
		}
	}
	return fmt.Errorf("lemon squeezy %s: too many pages", path)
}

// Connector reads one seller's Lemon Squeezy account. It implements revenue.Connector.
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
func (*Connector) Kind() string { return "lemon_squeezy" }

// AuthorizeURL implements revenue.Connector: Lemon Squeezy uses an API key.
func (*Connector) AuthorizeURL(string) string { return "" }

// Sync implements revenue.Connector.
func (k *Connector) Sync(ctx context.Context, since time.Time) ([]revenue.MonthMetrics, error) {
	res, err := k.Compute(ctx, since)
	return res.Months, err
}

// Compute is Sync plus the warnings the importer stores for the seller.
func (k *Connector) Compute(ctx context.Context, since time.Time) (revenue.Result, error) {
	snap, err := k.Fetch(ctx, since)
	if err != nil {
		return revenue.Result{}, err
	}
	now := k.now()
	months := (now.Year()-since.Year())*12 + int(now.Month()-since.Month())
	if months < 1 {
		months = 1
	}
	res := revenue.Compute(snap, revenue.Options{Currency: k.currency, FX: k.fx, Now: now, Months: months})
	if len(snap.Subscriptions) > 0 {
		res.Warnings = append(res.Warnings, "Lemon Squeezy gives no price history, so MRR uses each plan's current price. Revenue is exact.")
	}
	return res, nil
}

type variant struct {
	Price          int64  `json:"price"`
	IsSubscription bool   `json:"is_subscription"`
	Interval       string `json:"interval"`
	IntervalCount  int    `json:"interval_count"`
}

// Fetch downloads stores (for currency), variants (for plan prices),
// subscriptions, orders and subscription invoices.
func (k *Connector) Fetch(ctx context.Context, since time.Time) (revenue.Snapshot, error) {
	var snap revenue.Snapshot
	c := k.client

	storeCurrency := map[string]string{}
	if err := c.list(ctx, k.key, "/stores", func(r resource) {
		var a struct {
			Currency string `json:"currency"`
		}
		if json.Unmarshal(r.Attributes, &a) == nil {
			storeCurrency[r.ID] = strings.ToUpper(a.Currency)
		}
	}); err != nil {
		return snap, err
	}
	variants := map[string]variant{}
	if err := c.list(ctx, k.key, "/variants", func(r resource) {
		var v variant
		if json.Unmarshal(r.Attributes, &v) == nil {
			variants[r.ID] = v
		}
	}); err != nil {
		return snap, err
	}
	if err := c.list(ctx, k.key, "/subscriptions", func(r resource) {
		if s, ok := MapSubscription(r, variants, storeCurrency); ok {
			snap.Subscriptions = append(snap.Subscriptions, s)
		}
	}); err != nil {
		return snap, err
	}
	collect := func(path string, mapper func(resource) []revenue.Payment) error {
		return c.list(ctx, k.key, path, func(r resource) {
			for _, p := range mapper(r) {
				if !p.When.Before(since) {
					snap.Payments = append(snap.Payments, p)
				}
			}
		})
	}
	if err := collect("/orders", MapOrder); err != nil {
		return snap, err
	}
	err := collect("/subscription-invoices", MapInvoice)
	return snap, err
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

// MapSubscription converts a subscription using the variant for its price and
// the store for its currency. Test-mode subscriptions are ignored.
func MapSubscription(r resource, variants map[string]variant, storeCurrency map[string]string) (revenue.Subscription, bool) {
	var a struct {
		StoreID    int64  `json:"store_id"`
		CustomerID int64  `json:"customer_id"`
		VariantID  int64  `json:"variant_id"`
		Status     string `json:"status"`
		TestMode   bool   `json:"test_mode"`
		TrialEnds  string `json:"trial_ends_at"`
		EndsAt     string `json:"ends_at"`
		CreatedAt  string `json:"created_at"`
		UpdatedAt  string `json:"updated_at"`
		Item       *struct {
			Quantity int64 `json:"quantity"`
		} `json:"first_subscription_item"`
	}
	if json.Unmarshal(r.Attributes, &a) != nil || r.ID == "" || a.TestMode {
		return revenue.Subscription{}, false
	}
	created := parseTime(a.CreatedAt)
	v, ok := variants[strconv.FormatInt(a.VariantID, 10)]
	if created == nil || !ok || !v.IsSubscription {
		return revenue.Subscription{}, false
	}
	s := revenue.Subscription{
		ID: r.ID, CustomerID: strconv.FormatInt(a.CustomerID, 10), Start: *created,
		Currency: storeCurrency[strconv.FormatInt(a.StoreID, 10)],
	}
	qty := int64(1)
	if a.Item != nil && a.Item.Quantity > 1 {
		qty = a.Item.Quantity
	}
	s.Items = []revenue.Item{{UnitAmount: v.Price, Quantity: qty, Interval: v.Interval, IntervalCount: v.IntervalCount}}
	if te := parseTime(a.TrialEnds); te != nil {
		s.TrialStart, s.TrialEnd = created, te
	}
	// A cancelled subscription keeps running until ends_at; paused, unpaid and
	// expired ones stopped when they were last updated if no end date is given.
	switch a.Status {
	case "cancelled", "expired", "paused", "unpaid":
		s.End = parseTime(a.EndsAt)
		if s.End == nil {
			s.End = parseTime(a.UpdatedAt)
		}
	}
	return s, true
}

// MapOrder converts an order into money received and, if refunded, money out.
func MapOrder(r resource) []revenue.Payment {
	var a struct {
		Currency       string `json:"currency"`
		Status         string `json:"status"`
		Total          int64  `json:"total"`
		Tax            int64  `json:"tax"`
		RefundedAmount int64  `json:"refunded_amount"`
		CreatedAt      string `json:"created_at"`
		TestMode       bool   `json:"test_mode"`
	}
	return mapPaid(r.Attributes, &a.Currency, &a.Status, &a.Total, &a.Tax, &a.RefundedAmount, &a.CreatedAt, &a.TestMode, &a, nil)
}

// MapInvoice converts a subscription invoice. The first invoice of a
// subscription is also an order, so it is skipped here.
func MapInvoice(r resource) []revenue.Payment {
	var a struct {
		Currency       string `json:"currency"`
		Status         string `json:"status"`
		Total          int64  `json:"total"`
		Tax            int64  `json:"tax"`
		RefundedAmount int64  `json:"refunded_amount"`
		CreatedAt      string `json:"created_at"`
		TestMode       bool   `json:"test_mode"`
		BillingReason  string `json:"billing_reason"`
	}
	return mapPaid(r.Attributes, &a.Currency, &a.Status, &a.Total, &a.Tax, &a.RefundedAmount, &a.CreatedAt, &a.TestMode, &a, func() bool { return a.BillingReason == "initial" })
}

func mapPaid(raw json.RawMessage, cur, status *string, total, tax, refunded *int64, created *string, test *bool, dst any, skip func() bool) []revenue.Payment {
	if json.Unmarshal(raw, dst) != nil || *test || (skip != nil && skip()) {
		return nil
	}
	switch *status {
	case "paid", "refunded", "partial_refund":
	default:
		return nil
	}
	when := parseTime(*created)
	if when == nil {
		return nil
	}
	c := strings.ToUpper(*cur)
	var out []revenue.Payment
	if net := *total - *tax; net > 0 {
		out = append(out, revenue.Payment{When: *when, Currency: c, Cents: net})
	}
	if *refunded > 0 {
		out = append(out, revenue.Payment{When: *when, Currency: c, Cents: *refunded, Refund: true})
	}
	return out
}
