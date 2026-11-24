// Package paddle reads a seller's Paddle Billing account with a read-only API
// key and maps it into revenue.Snapshot. It never writes to the account.
package paddle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	liveBase    = "https://api.paddle.com"
	sandboxBase = "https://sandbox-api.paddle.com"
	maxPages    = 400
)

// ErrSandboxKey means a sandbox key was given with no base URL override: sandbox
// data must never verify a real listing.
var ErrSandboxKey = errors.New("paddle sandbox key")

// Client talks to Paddle. Safe for concurrent use.
type Client struct {
	base string // override; empty = live API
	http *http.Client
}

// New builds a Client. base is only set in tests.
func New(base string) *Client {
	return &Client{base: strings.TrimRight(strings.TrimSpace(base), "/"), http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) baseFor(key string) (string, error) {
	if c.base != "" {
		return c.base, nil
	}
	if strings.HasPrefix(key, "pdl_sdbx_") {
		return sandboxBase, ErrSandboxKey
	}
	return liveBase, nil
}

// Validate checks the key against Paddle and returns a stable reference for the
// account. Paddle has no account id endpoint, so it is a fingerprint of the key.
func (c *Client) Validate(ctx context.Context, key string) (string, error) {
	if _, err := c.baseFor(key); err != nil {
		return "", err
	}
	if err := c.do(ctx, key, "/subscriptions", url.Values{"per_page": {"1"}}, nil); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte("paddle:" + key))
	return "key_" + hex.EncodeToString(sum[:8]), nil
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
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return redact(err, key)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %w: paddle status %d", revenue.ErrRevoked, revenue.ErrInvalidKey, resp.StatusCode)
	case resp.StatusCode/100 != 2:
		return fmt.Errorf("paddle status %d", resp.StatusCode)
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

// redact keeps the key out of errors that echo the request.
func redact(err error, key string) error {
	return errors.New(strings.ReplaceAll(err.Error(), key, "[redacted]"))
}

// list pages through a list endpoint, following Paddle's cursor.
func (c *Client) list(ctx context.Context, key, path string, q url.Values, each func(json.RawMessage)) error {
	q = cloneValues(q)
	for page := 0; page < maxPages; page++ {
		var out struct {
			Data []json.RawMessage `json:"data"`
			Meta struct {
				Pagination struct {
					Next    string `json:"next"`
					HasMore bool   `json:"has_more"`
				} `json:"pagination"`
			} `json:"meta"`
		}
		if err := c.do(ctx, key, path, q, &out); err != nil {
			return err
		}
		for _, raw := range out.Data {
			each(raw)
		}
		next := out.Meta.Pagination.Next
		if !out.Meta.Pagination.HasMore || next == "" {
			return nil
		}
		// Only the query of the cursor URL is used; the host is always our own.
		nu, err := url.Parse(next)
		if err != nil {
			return err
		}
		q = nu.Query()
	}
	return fmt.Errorf("paddle %s: too many pages", path)
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, vs := range v {
		out[k] = append([]string(nil), vs...)
	}
	return out
}

// Connector reads one seller's Paddle account. It implements revenue.Connector.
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
func (*Connector) Kind() string { return "paddle" }

// AuthorizeURL implements revenue.Connector: Paddle uses an API key.
func (*Connector) AuthorizeURL(string) string { return "" }

// Sync implements revenue.Connector.
func (k *Connector) Sync(ctx context.Context, since time.Time) ([]revenue.MonthMetrics, error) {
	res, err := k.Compute(ctx, since)
	return res.Months, err
}

// Compute is Sync plus the warnings the importer stores for the seller.
func (k *Connector) Compute(ctx context.Context, since time.Time) (revenue.Result, error) {
	snap, discounted, err := k.Fetch(ctx, since)
	if err != nil {
		return revenue.Result{}, err
	}
	now := k.now()
	months := (now.Year()-since.Year())*12 + int(now.Month()-since.Month())
	if months < 1 {
		months = 1
	}
	res := revenue.Compute(snap, revenue.Options{Currency: k.currency, FX: k.fx, Now: now, Months: months})
	if discounted {
		res.Warnings = append(res.Warnings, "Some Paddle subscriptions have discounts, which MRR doesn't subtract. Revenue is exact.")
	}
	return res, nil
}

// Fetch downloads subscriptions, completed transactions and approved refunds.
func (k *Connector) Fetch(ctx context.Context, since time.Time) (snap revenue.Snapshot, discounted bool, err error) {
	err = k.client.list(ctx, k.key, "/subscriptions", url.Values{"per_page": {"200"}}, func(raw json.RawMessage) {
		if s, ok := MapSubscription(raw); ok {
			snap.Subscriptions = append(snap.Subscriptions, s)
		}
		var d struct {
			Discount *struct{} `json:"discount"`
		}
		if json.Unmarshal(raw, &d) == nil && d.Discount != nil {
			discounted = true
		}
	})
	if err != nil {
		return snap, discounted, err
	}
	from := since.UTC().Format(time.RFC3339)
	err = k.client.list(ctx, k.key, "/transactions", url.Values{"status": {"completed"}, "billed_at[GTE]": {from}, "per_page": {"30"}}, func(raw json.RawMessage) {
		if p, ok := MapTransaction(raw); ok {
			snap.Payments = append(snap.Payments, p)
		}
	})
	if err != nil {
		return snap, discounted, err
	}
	err = k.client.list(ctx, k.key, "/adjustments", url.Values{"action": {"refund"}, "status": {"approved"}, "per_page": {"50"}}, func(raw json.RawMessage) {
		if p, ok := MapRefund(raw); ok && !p.When.Before(since) {
			snap.Payments = append(snap.Payments, p)
		}
	})
	return snap, discounted, err
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}

func amount(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

type wireSubscription struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	CustomerID  string `json:"customer_id"`
	Currency    string `json:"currency_code"`
	StartedAt   string `json:"started_at"`
	FirstBilled string `json:"first_billed_at"`
	CreatedAt   string `json:"created_at"`
	CanceledAt  string `json:"canceled_at"`
	PausedAt    string `json:"paused_at"`
	Items       []struct {
		Status   string `json:"status"`
		Quantity int64  `json:"quantity"`
		Trial    *struct {
			StartsAt string `json:"starts_at"`
			EndsAt   string `json:"ends_at"`
		} `json:"trial_dates"`
		Price struct {
			UnitPrice struct {
				Amount string `json:"amount"`
			} `json:"unit_price"`
			BillingCycle *struct {
				Interval  string `json:"interval"`
				Frequency int    `json:"frequency"`
			} `json:"billing_cycle"`
		} `json:"price"`
	} `json:"items"`
}

// MapSubscription converts a Paddle subscription. ok is false for objects that
// can't be read as one.
func MapSubscription(raw []byte) (revenue.Subscription, bool) {
	var w wireSubscription
	if json.Unmarshal(raw, &w) != nil || w.ID == "" || w.CustomerID == "" {
		return revenue.Subscription{}, false
	}
	s := revenue.Subscription{ID: w.ID, CustomerID: w.CustomerID, Currency: strings.ToUpper(w.Currency)}
	for _, v := range []string{w.StartedAt, w.FirstBilled, w.CreatedAt} {
		if t := parseTime(v); t != nil {
			s.Start = *t
			break
		}
	}
	switch w.Status {
	case "canceled":
		s.End = parseTime(w.CanceledAt)
		if s.End == nil {
			t := s.Start
			s.End = &t
		}
	case "paused":
		s.End = parseTime(w.PausedAt)
	}
	for _, it := range w.Items {
		if it.Status == "inactive" || it.Price.BillingCycle == nil {
			continue
		}
		s.Items = append(s.Items, revenue.Item{
			UnitAmount: amount(it.Price.UnitPrice.Amount), Quantity: max(it.Quantity, 1),
			Interval: it.Price.BillingCycle.Interval, IntervalCount: it.Price.BillingCycle.Frequency,
		})
		if it.Trial != nil && s.TrialStart == nil {
			s.TrialStart, s.TrialEnd = parseTime(it.Trial.StartsAt), parseTime(it.Trial.EndsAt)
		}
	}
	return s, true
}

// MapTransaction converts a completed transaction into money received, net of tax.
func MapTransaction(raw []byte) (revenue.Payment, bool) {
	var w struct {
		Status   string `json:"status"`
		Currency string `json:"currency_code"`
		BilledAt string `json:"billed_at"`
		Created  string `json:"created_at"`
		Details  struct {
			Totals struct {
				Total string `json:"total"`
				Tax   string `json:"tax"`
			} `json:"totals"`
		} `json:"details"`
	}
	if json.Unmarshal(raw, &w) != nil || w.Status != "completed" {
		return revenue.Payment{}, false
	}
	cents := amount(w.Details.Totals.Total) - amount(w.Details.Totals.Tax)
	when := parseTime(w.BilledAt)
	if when == nil {
		when = parseTime(w.Created)
	}
	if cents <= 0 || when == nil {
		return revenue.Payment{}, false
	}
	return revenue.Payment{When: *when, Currency: strings.ToUpper(w.Currency), Cents: cents}, true
}

// MapRefund converts an approved refund adjustment into money out.
func MapRefund(raw []byte) (revenue.Payment, bool) {
	var w struct {
		Action   string `json:"action"`
		Status   string `json:"status"`
		Currency string `json:"currency_code"`
		Created  string `json:"created_at"`
		Totals   struct {
			Total string `json:"total"`
			Tax   string `json:"tax"`
		} `json:"totals"`
	}
	if json.Unmarshal(raw, &w) != nil || w.Action != "refund" || w.Status != "approved" {
		return revenue.Payment{}, false
	}
	cents := amount(w.Totals.Total) - amount(w.Totals.Tax)
	when := parseTime(w.Created)
	if cents <= 0 || when == nil {
		return revenue.Payment{}, false
	}
	return revenue.Payment{When: *when, Currency: strings.ToUpper(w.Currency), Cents: cents, Refund: true}, true
}
