// Package revenue turns a payment processor's raw records into the monthly
// metrics Product Exit stores. Everything here is pure: connectors fetch and
// map records, Compute does the arithmetic, so it can be tested on fixtures.
package revenue

import (
	"context"
	"errors"
	"math/big"
	"time"
)

// ErrRevoked means the provider no longer accepts the seller's credentials.
var ErrRevoked = errors.New("revenue source access was revoked")

// ErrInvalidKey means the provider rejected an API key on connect.
var ErrInvalidKey = errors.New("the provider rejected the API key")

// Connector is a read-only link to a seller's payment processor.
type Connector interface {
	// Kind is the product_sources kind: stripe, paddle, lemon_squeezy or dodo_payments.
	Kind() string
	// AuthorizeURL is where the seller grants read-only access. Connectors
	// that use API keys return "".
	AuthorizeURL(state string) string
	// Sync returns one MonthMetrics per month from since to now, oldest first.
	Sync(ctx context.Context, since time.Time) ([]MonthMetrics, error)
}

// MonthMetrics is one month of computed figures, in the listing currency.
// Pointer fields are nil when the source can't know them.
type MonthMetrics struct {
	Period time.Time // first day of the month, UTC

	MRRCents        int64
	RevenueCents    int64
	PayingCustomers int

	NewMRRCents          int64
	ExpansionMRRCents    int64
	ContractionMRRCents  int64
	ChurnedMRRCents      int64
	ReactivationMRRCents int64
	CustomersStart       int
	CustomersNew         int
	CustomersChurned     int

	TopCustomerShareBps   int
	Top10CustomerShareBps int

	// OriginalCurrency is the currency most of the MRR was billed in, when it
	// differs from the listing currency (empty otherwise).
	OriginalCurrency string
	OriginalMRRCents int64
}

// Interval is a billing interval.
const (
	IntervalDay   = "day"
	IntervalWeek  = "week"
	IntervalMonth = "month"
	IntervalYear  = "year"
)

// Item is one priced line of a subscription.
type Item struct {
	UnitAmount    int64 // smallest currency unit
	Quantity      int64
	Interval      string
	IntervalCount int
}

// Discount is a coupon on a subscription.
type Discount struct {
	PercentOff float64 // 0-100
	AmountOff  int64   // per invoice, in the subscription currency
	Once       bool    // applies to one invoice only, so it is not recurring
	Start      time.Time
	End        *time.Time // nil = forever
}

// Subscription is a customer's recurring plan.
type Subscription struct {
	ID         string
	CustomerID string
	Currency   string // lowercase or uppercase ISO code
	// Incomplete subscriptions never started and are ignored.
	Incomplete bool
	Start      time.Time
	// End is when it actually stopped, nil while it runs. A subscription set to
	// cancel at period end still runs until then.
	End        *time.Time
	TrialStart *time.Time
	TrialEnd   *time.Time
	Items      []Item
	Discount   *Discount
}

// Payment is money in (a paid invoice or a one-off charge) or out (a refund).
type Payment struct {
	When     time.Time
	Currency string
	Cents    int64
	Refund   bool
}

// Snapshot is everything fetched from a processor.
type Snapshot struct {
	Subscriptions []Subscription
	Payments      []Payment
}

// FX converts amounts. Rate returns how many units of `to` one unit of `from`
// is worth at `at`.
type FX interface {
	Rate(from, to string, at time.Time) (*big.Rat, bool)
}
