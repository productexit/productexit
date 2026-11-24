package models

import (
	"time"

	"github.com/google/uuid"
)

// Billing product kinds and entitlement subjects and sources.
const (
	BillingKindOneTime      = "one_time"
	BillingKindSubscription = "subscription"

	SubjectListing = "listing" // subject_id is the product (Studio listing) id
	SubjectUser    = "user"    // subject_id is the user's own id

	EntitlementCheckout     = "checkout"
	EntitlementSubscription = "subscription"
	EntitlementAdmin        = "admin"
	EntitlementReferral     = "referral"
)

// BillingProduct is a catalog entry. Code refers to it by Key, never by Stripe
// price id; the Stripe ids stay on the server.
type BillingProduct struct {
	Key             string         `json:"key"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	Kind            string         `json:"kind"`
	AmountCents     int64          `json:"amountCents"`
	Currency        string         `json:"currency"`
	Interval        string         `json:"interval"`
	Active          bool           `json:"active"`
	Synced          bool           `json:"synced"` // a Stripe price exists for the current amount
	Metadata        map[string]any `json:"metadata"`
	StripeProductID string         `json:"-"`
	StripePriceID   string         `json:"-"`
}

// Subject is what an entitlement applies to.
func (p BillingProduct) Subject() string {
	if s, _ := p.Metadata["subject"].(string); s == SubjectListing {
		return SubjectListing
	}
	return SubjectUser
}

// BuyerPro is the buyer membership. Catalog entries that confer it (one per
// billing interval) set metadata.grants to this.
const BuyerPro = "buyer_pro"

// Grants is the right this entry confers: metadata.grants, or its own key.
func (p BillingProduct) Grants() string {
	if g, _ := p.Metadata["grants"].(string); g != "" {
		return g
	}
	return p.Key
}

// DurationDays is how long a one-time purchase lasts; 0 means it never ends.
func (p BillingProduct) DurationDays() int {
	switch n := p.Metadata["duration_days"].(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// Entitlement is a right a user holds, bought or granted.
type Entitlement struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"userId"`
	ProductKey  string     `json:"productKey"`
	ProductName string     `json:"productName"`
	SubjectType string     `json:"subjectType"`
	SubjectID   uuid.UUID  `json:"subjectId"`
	StartsAt    time.Time  `json:"startsAt"`
	EndsAt      *time.Time `json:"endsAt"`
	Source      string     `json:"source"`
	RevokedAt   *time.Time `json:"revokedAt"`
	Active      bool       `json:"active"`
	// GraceUntil is set while a failed subscription payment is being retried:
	// access lasts until then.
	GraceUntil *time.Time `json:"graceUntil"`
}

// Purchase is one payment: a Checkout Session or a later subscription invoice.
type Purchase struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"-"`
	ProductKey  string     `json:"productKey"`
	ProductName string     `json:"productName"`
	SubjectType string     `json:"subjectType"`
	SubjectID   uuid.UUID  `json:"subjectId"`
	Status      string     `json:"status"`
	AmountCents int64      `json:"amountCents"`
	Currency    string     `json:"currency"`
	CreatedAt   time.Time  `json:"createdAt"`
	PaidAt      *time.Time `json:"paidAt"`
}

// MyBilling is the account billing page.
type MyBilling struct {
	Purchases    []Purchase    `json:"purchases"`
	Entitlements []Entitlement `json:"entitlements"`
	CanManage    bool          `json:"canManage"` // has a Stripe customer, so the portal can open
}
