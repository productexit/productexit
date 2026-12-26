package models

import (
	"time"

	"github.com/google/uuid"
)

// Listing plans.
const (
	PlanBasic   = "basic"
	PlanPlus    = "plus"
	PlanPremium = "premium"
)

// PaidPlans are the plans that cost money, best first.
var PaidPlans = []string{PlanPremium, PlanPlus}

// PlanRank orders plans: a higher rank includes everything below it.
func PlanRank(plan string) int {
	switch plan {
	case PlanPremium:
		return 2
	case PlanPlus:
		return 1
	}
	return 0
}

// PlanName is a plan's display name.
func PlanName(plan string) string {
	switch plan {
	case PlanPremium:
		return "Premium"
	case PlanPlus:
		return "Plus"
	}
	return "Basic"
}

// Featured placement catalog keys. A catalog entry with metadata.grants =
// "featured" counts too.
const (
	Featured7Days  = "featured_7d"
	Featured30Days = "featured_30d"
	FeaturedGrant  = "featured"
)

// IsFeatured reports whether a catalog entry buys a featured placement.
func (p BillingProduct) IsFeatured() bool {
	return p.Key == Featured7Days || p.Key == Featured30Days || p.Grants() == FeaturedGrant
}

// PlanOption is one choice in the publish flow.
type PlanOption struct {
	Plan string `json:"plan"`
	Name string `json:"name"`
	// ProductKey is the catalog entry to buy; empty for basic.
	ProductKey  string `json:"productKey"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	// Available means it can be used now: already paid for, or on sale.
	Available bool `json:"available"`
	// Paid means no payment is needed to publish with it.
	Paid bool `json:"paid"`
	// FeeBps is the success fee on a sale under this plan.
	FeeBps       int  `json:"feeBps"`
	HomepageDays int  `json:"homepageDays"`
	ReviewCall   bool `json:"reviewCall"`
}

// BoostOption is a featured placement on sale.
type BoostOption struct {
	ProductKey  string `json:"productKey"`
	Name        string `json:"name"`
	Days        int    `json:"days"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
}

// StudioPromotion is what the seller sees about plans and featuring for one product.
type StudioPromotion struct {
	// Plan is the current listing's plan.
	Plan   string        `json:"plan"`
	Plans  []PlanOption  `json:"plans"`
	Boosts []BoostOption `json:"boosts"`
	// FeaturedFrom is set only while a bought placement hasn't started (early
	// access); FeaturedUntil is the end of the last one bought.
	FeaturedFrom  *time.Time `json:"featuredFrom"`
	FeaturedUntil *time.Time `json:"featuredUntil"`
	HomepageUntil *time.Time `json:"homepageUntil"`
	// AdminFeature is set while an admin's promotion features the current listing.
	AdminFeature *AdminFeature `json:"adminFeature"`
}

// AdminFeature tells the seller that Product Exit features the listing for free.
// A nil EndsAt means until the listing is sold or removed.
type AdminFeature struct {
	EndsAt *time.Time `json:"endsAt"`
	// PublicAt is when the listing reaches the strip; set only while that is
	// still in the future (early access), else nil.
	PublicAt *time.Time `json:"publicAt"`
}

// ProductRevenue is what one catalog entry has earned, in one currency.
type ProductRevenue struct {
	ProductKey      string `json:"productKey"`
	ProductName     string `json:"productName"`
	Currency        string `json:"currency"`
	Payments        int    `json:"payments"`
	GrossCents      int64  `json:"grossCents"`
	RefundedCents   int64  `json:"refundedCents"`
	NetCents        int64  `json:"netCents"`
	Last30DaysCents int64  `json:"last30DaysCents"`
	// ActiveGrants counts free entitlements staff have given that are in force.
	ActiveGrants int `json:"activeGrants"`
}

// RefundDue is a plan payment to refund in Stripe after a platform-fault removal.
type RefundDue struct {
	ListingID     uuid.UUID `json:"listingId"`
	ListingName   string    `json:"listingName"`
	Plan          string    `json:"plan"`
	AmountCents   int64     `json:"amountCents"`
	Currency      string    `json:"currency"`
	PaymentIntent string    `json:"paymentIntent"`
	DueSince      time.Time `json:"dueSince"`
}

// Staff task kinds: the premium review call, and boost follow-ups in Meta Ads
// Manager and Stripe (epic 32 phase B).
const (
	TaskReviewCall  = "review_call"
	TaskBoostPause  = "boost_pause"
	TaskBoostResume = "boost_resume"
	TaskBoostStop   = "boost_stop"
	TaskBoostRefund = "boost_refund"
	// Phase C: a Marketing API launch that kept failing, and an ad Meta disapproved.
	TaskBoostLaunchFailed = "boost_launch_failed"
	TaskBoostMetaRejected = "boost_meta_rejected"
	// A running boost paused for a new ad after the NDA mask changed: staff review it.
	TaskBoostReview = "boost_review"
	// An Escrow.com transaction that no longer matches its deal, and a payment
	// the cardholder disputed.
	TaskEscrowMismatch = "escrow_mismatch"
	TaskPaymentDispute = "payment_dispute"
)

// StaffTask is a manual follow-up, such as a premium review call.
type StaffTask struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// BoostID is set for boost follow-ups; Detail says what to do.
	BoostID *uuid.UUID `json:"boostId"`
	Detail  string     `json:"detail"`
	// ListingID is nil only for a boost paid for a product deleted before the
	// payment arrived (the detail names the payment to refund).
	ListingID   *uuid.UUID `json:"listingId"`
	ListingName string     `json:"listingName"`
	SellerID    uuid.UUID  `json:"sellerId"`
	SellerName  string     `json:"sellerName"`
	SellerEmail string     `json:"sellerEmail"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt"`
}
