package stripeconnect

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/productexit/productexit/server/internal/revenue"
)

// Connector reads one seller's Stripe account. It implements revenue.Connector.
type Connector struct {
	client   *Client
	token    string
	currency string
	fx       revenue.FX
	now      func() time.Time
}

// NewConnector reads with the seller's access token and reports in currency.
func NewConnector(c *Client, accessToken, currency string, fx revenue.FX) *Connector {
	return &Connector{client: c, token: accessToken, currency: currency, fx: fx, now: time.Now}
}

// Kind implements revenue.Connector.
func (*Connector) Kind() string { return "stripe" }

// AuthorizeURL implements revenue.Connector.
func (k *Connector) AuthorizeURL(state string) string {
	u, err := k.client.AuthorizeURL(state)
	if err != nil {
		return ""
	}
	return u
}

// Sync implements revenue.Connector. since limits the payments fetched; the
// subscriptions are always read in full because MRR depends on all of them.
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
	return revenue.Compute(snap, revenue.Options{Currency: k.currency, FX: k.fx, Now: now, Months: months}), nil
}

// Fetch downloads subscriptions, paid invoices, one-off charges and refunds.
func (k *Connector) Fetch(ctx context.Context, since time.Time) (revenue.Snapshot, error) {
	var snap revenue.Snapshot
	c := k.client

	err := c.list(ctx, k.token, "/subscriptions", mapValues("status", "all"), func(raw json.RawMessage) error {
		if s, ok := MapSubscription(raw); ok {
			snap.Subscriptions = append(snap.Subscriptions, s)
		}
		return nil
	})
	if err != nil {
		return snap, err
	}
	created := mapValues("created[gte]", unix(since))
	paid := mapValues("created[gte]", unix(since), "status", "paid")
	if err := c.list(ctx, k.token, "/invoices", paid, func(raw json.RawMessage) error {
		if p, ok := MapInvoice(raw); ok {
			snap.Payments = append(snap.Payments, p)
		}
		return nil
	}); err != nil {
		return snap, err
	}
	if err := c.list(ctx, k.token, "/charges", created, func(raw json.RawMessage) error {
		if p, ok := MapCharge(raw); ok {
			snap.Payments = append(snap.Payments, p)
		}
		return nil
	}); err != nil {
		return snap, err
	}
	err = c.list(ctx, k.token, "/refunds", created, func(raw json.RawMessage) error {
		if p, ok := MapRefund(raw); ok {
			snap.Payments = append(snap.Payments, p)
		}
		return nil
	})
	return snap, err
}

func mapValues(kv ...string) map[string][]string {
	out := map[string][]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i]] = []string{kv[i+1]}
	}
	return out
}

func ts(n int64) *time.Time {
	if n <= 0 {
		return nil
	}
	t := time.Unix(n, 0).UTC()
	return &t
}

type wireItem struct {
	Quantity int64 `json:"quantity"`
	Price    struct {
		UnitAmount int64 `json:"unit_amount"`
		Recurring  *struct {
			Interval      string `json:"interval"`
			IntervalCount int    `json:"interval_count"`
		} `json:"recurring"`
	} `json:"price"`
}

type wireSubscription struct {
	ID         string `json:"id"`
	Customer   string `json:"customer"`
	Status     string `json:"status"`
	Currency   string `json:"currency"`
	StartDate  int64  `json:"start_date"`
	Created    int64  `json:"created"`
	EndedAt    int64  `json:"ended_at"`
	CanceledAt int64  `json:"canceled_at"`
	TrialStart int64  `json:"trial_start"`
	TrialEnd   int64  `json:"trial_end"`
	CancelAt   int64  `json:"cancel_at"`
	Items      struct {
		Data []wireItem `json:"data"`
	} `json:"items"`
	Discount *struct {
		Start  int64 `json:"start"`
		End    int64 `json:"end"`
		Coupon *struct {
			PercentOff float64 `json:"percent_off"`
			AmountOff  int64   `json:"amount_off"`
			Duration   string  `json:"duration"`
		} `json:"coupon"`
	} `json:"discount"`
}

// MapSubscription converts a Stripe subscription object. ok is false for
// objects that can't be read as one.
func MapSubscription(raw []byte) (revenue.Subscription, bool) {
	var w wireSubscription
	if json.Unmarshal(raw, &w) != nil || w.ID == "" || w.Customer == "" {
		return revenue.Subscription{}, false
	}
	start := w.StartDate
	if start == 0 {
		start = w.Created
	}
	s := revenue.Subscription{
		ID: w.ID, CustomerID: w.Customer, Currency: strings.ToUpper(w.Currency),
		Incomplete: w.Status == "incomplete" || w.Status == "incomplete_expired",
		TrialStart: ts(w.TrialStart), TrialEnd: ts(w.TrialEnd),
	}
	if t := ts(start); t != nil {
		s.Start = *t
	}
	// Stripe sets ended_at when it stops. A cancellation scheduled for the end
	// of the period only ends it then; before that ended_at is empty.
	switch {
	case w.EndedAt > 0:
		s.End = ts(w.EndedAt)
	case w.Status == "canceled" && w.CanceledAt > 0:
		s.End = ts(w.CanceledAt)
	}
	for _, it := range w.Items.Data {
		if it.Price.Recurring == nil {
			continue
		}
		s.Items = append(s.Items, revenue.Item{
			UnitAmount: it.Price.UnitAmount, Quantity: maxInt64(it.Quantity, 1),
			Interval: it.Price.Recurring.Interval, IntervalCount: it.Price.Recurring.IntervalCount,
		})
	}
	if d := w.Discount; d != nil && d.Coupon != nil {
		start := ts(d.Start)
		disc := &revenue.Discount{
			PercentOff: d.Coupon.PercentOff, AmountOff: d.Coupon.AmountOff,
			Once: d.Coupon.Duration == "once", End: ts(d.End),
		}
		if start != nil {
			disc.Start = *start
		} else {
			disc.Start = s.Start
		}
		s.Discount = disc
	}
	return s, true
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// MapInvoice converts a paid invoice into money received.
func MapInvoice(raw []byte) (revenue.Payment, bool) {
	var w struct {
		Status            string `json:"status"`
		AmountPaid        int64  `json:"amount_paid"`
		Currency          string `json:"currency"`
		Created           int64  `json:"created"`
		StatusTransitions struct {
			PaidAt int64 `json:"paid_at"`
		} `json:"status_transitions"`
	}
	if json.Unmarshal(raw, &w) != nil || w.Status != "paid" || w.AmountPaid <= 0 {
		return revenue.Payment{}, false
	}
	when := w.StatusTransitions.PaidAt
	if when == 0 {
		when = w.Created
	}
	return revenue.Payment{When: at(when), Currency: strings.ToUpper(w.Currency), Cents: w.AmountPaid}, true
}

// MapCharge converts a one-off charge. Charges that belong to an invoice are
// skipped, because the invoice already counted them.
func MapCharge(raw []byte) (revenue.Payment, bool) {
	var w struct {
		Paid     bool    `json:"paid"`
		Status   string  `json:"status"`
		Invoice  *string `json:"invoice"`
		Amount   int64   `json:"amount"`
		Currency string  `json:"currency"`
		Created  int64   `json:"created"`
	}
	if json.Unmarshal(raw, &w) != nil || !w.Paid || w.Status != "succeeded" || w.Amount <= 0 || (w.Invoice != nil && *w.Invoice != "") {
		return revenue.Payment{}, false
	}
	return revenue.Payment{When: at(w.Created), Currency: strings.ToUpper(w.Currency), Cents: w.Amount}, true
}

// MapRefund converts a successful refund into money out.
func MapRefund(raw []byte) (revenue.Payment, bool) {
	var w struct {
		Status   string `json:"status"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Created  int64  `json:"created"`
	}
	if json.Unmarshal(raw, &w) != nil || w.Status != "succeeded" || w.Amount <= 0 {
		return revenue.Payment{}, false
	}
	return revenue.Payment{When: at(w.Created), Currency: strings.ToUpper(w.Currency), Cents: w.Amount, Refund: true}, true
}

func at(n int64) time.Time { return time.Unix(n, 0).UTC() }
