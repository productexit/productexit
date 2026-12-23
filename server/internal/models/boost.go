package models

import (
	"time"

	"github.com/google/uuid"
)

// BoostGrant is metadata.grants of a boost package (epic 32 phase B).
const BoostGrant = "boost"

// IsBoost reports whether a catalog entry buys a listing boost.
func (p BillingProduct) IsBoost() bool { return p.Grants() == BoostGrant }

// metaInt reads a whole-number metadata value (JSON numbers decode as float64).
func (p BillingProduct) metaInt(key string) int64 {
	switch n := p.Metadata[key].(type) {
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	}
	return 0
}

// MediaBudgetCents is the part of a boost's price spent on ads.
func (p BillingProduct) MediaBudgetCents() int64 { return p.metaInt("media_budget_cents") }

// MinReach is a boost package's delivery promise: people reached.
func (p BillingProduct) MinReach() int64 { return p.metaInt("min_reach") }

// Boost statuses. See BoostService.transition for the allowed moves.
const (
	BoostPendingApproval  = "pending_approval"
	BoostChangesRequested = "changes_requested"
	BoostApproved         = "approved"
	BoostScheduled        = "scheduled"
	BoostRunning          = "running"
	BoostPaused           = "paused"
	BoostCompleted        = "completed"
	BoostCancelled        = "cancelled"
	BoostRejected         = "rejected"
	BoostNeedsRefund      = "needs_refund"
)

// BoostActiveStatuses hold the listing's one boost slot (boost_one_active_per_listing).
var BoostActiveStatuses = []string{BoostPendingApproval, BoostChangesRequested, BoostApproved, BoostScheduled, BoostRunning, BoostPaused}

// Why a boost is paused.
const (
	BoostPauseUnderOffer       = "under_offer"
	BoostPauseMaskChanged      = "mask_changed"
	BoostPauseStaff            = "staff"
	BoostPausePlatformRejected = "platform_rejected"
)

// Boost fulfilment modes: staff in Ads Manager (phase B) or the Marketing API (phase C).
const (
	BoostManual  = "manual"
	BoostMetaAPI = "meta_api"
)

// Ad creative formats and their pixel sizes.
const (
	BoostFormatSquare    = "square"    // 1080x1080, feed
	BoostFormatVertical  = "vertical"  // 1080x1920, stories and reels
	BoostFormatLandscape = "landscape" // 1200x628, right column and link ads
)

// BoostFormats lists every format, in the order they are shown.
var BoostFormats = []string{BoostFormatSquare, BoostFormatVertical, BoostFormatLandscape}

// Ad copy limits (Meta's recommended lengths), in characters.
const (
	BoostHeadlineMax    = 40
	BoostPrimaryTextMax = 125
	BoostDescriptionMax = 30
)

// BoostCopy is the ad's text.
type BoostCopy struct {
	Headline    string `json:"headline"`
	PrimaryText string `json:"primaryText"`
	Description string `json:"description"`
}

// BoostCreativeInputs are the masked listing fields the images are drawn
// from, frozen with the copy so the images always match the snapshot.
type BoostCreativeInputs struct {
	Name          string `json:"name"` // the name, or HiddenListingTitle ("A SaaS business in {category}")
	Tagline       string `json:"tagline"`
	CategoryLabel string `json:"categoryLabel"`
	StageLabel    string `json:"stageLabel"`
	PriceLabel    string `json:"priceLabel"` // "Asking price" or "Starting bid"
	PriceText     string `json:"priceText"`
	// VerifiedRevenue is true only when revenue is connector-verified and the
	// NDA doesn't hide financials (rule 3); MRRText is set only then.
	VerifiedRevenue bool   `json:"verifiedRevenue"`
	MRRText         string `json:"mrrText"`
	// RevenueSource is where the newest month's figures came from (stripe,
	// paddle, lemon_squeezy, dodo_payments, self_reported or ""). MRRText needs a connector.
	RevenueSource string `json:"revenueSource"`
	ShowLogo      bool   `json:"showLogo"`
	// Path is the listing's canonical path (the generic slug while identity is hidden).
	Path string `json:"path"`
}

// BoostCreative is boost_campaigns.creative: the snapshot staff and the
// seller approve. Version goes up each time it is regenerated.
type BoostCreative struct {
	Version         int                 `json:"version"`
	TemplateVersion string              `json:"templateVersion"`
	ContentHash     string              `json:"contentHash"`
	Shown           []string            `json:"shown"` // NDA sections whose content it shows
	Inputs          BoostCreativeInputs `json:"inputs"`
	Copy            BoostCopy           `json:"copy"`
	// Generated is the copy as the templates wrote it, before any edit.
	Generated BoostCopy `json:"generated"`
	// EditedBy is "", "seller" or "staff": who last changed the copy.
	EditedBy string `json:"editedBy"`
	// Images maps a format to its storage key under ads/; empty until drawn.
	Images map[string]string `json:"images"`
	// LogoKey is the logo as it was when the snapshot was taken, copied under
	// ads/<boost id>/ ("" when the snapshot shows no logo, or none was set),
	// so a later logo change never reaches an approved ad.
	LogoKey string `json:"logoKey"`
}

// BoostPackage is a boost on sale.
type BoostPackage struct {
	ProductKey       string `json:"productKey"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	AmountCents      int64  `json:"amountCents"`
	Currency         string `json:"currency"`
	Days             int    `json:"days"`
	MediaBudgetCents int64  `json:"mediaBudgetCents"`
	MinReach         int64  `json:"minReach"`
}

// Coarse reasons a listing can't be boosted (the BOOST_NOT_AVAILABLE reason).
const (
	BoostReasonDisabled       = "disabled"
	BoostReasonNotPublic      = "not_public"
	BoostReasonAlreadyBoosted = "already_boosted"
)

// BoostEligibility says whether the listing can be boosted now. Reason is one
// of the coarse codes; Detail names the listing state for the UI: draft,
// in_review, early_access, under_offer, ended, sold, removed, no_listing.
type BoostEligibility struct {
	Eligible bool   `json:"eligible"`
	Reason   string `json:"reason"`
	Detail   string `json:"detail"`
	Message  string `json:"message"`
}

// BoostDay is one day of delivery.
type BoostDay struct {
	Day         string `json:"day"` // YYYY-MM-DD
	Impressions int64  `json:"impressions"`
	Reach       int64  `json:"reach"`
	Clicks      int64  `json:"clicks"`
	SpendCents  int64  `json:"spendCents"`
	Source      string `json:"source"`
}

// BoostWindowCounts is what happened on the listing during the boost, from
// our own analytics. Counts only: "during your boost", never "caused by".
type BoostWindowCounts struct {
	PaidViews   int `json:"paidViews"`
	NDARequests int `json:"ndaRequests"`
	Messages    int `json:"messages"`
	Watches     int `json:"watches"`
	Offers      int `json:"offers"`
}

// Boost is one boost as its seller sees it.
type Boost struct {
	ID               uuid.UUID     `json:"id"`
	ProductID        uuid.UUID     `json:"productId"`
	ListingID        uuid.UUID     `json:"listingId"`
	PackageKey       string        `json:"packageKey"`
	PackageName      string        `json:"packageName"`
	Status           string        `json:"status"`
	PauseReason      string        `json:"pauseReason"`
	PriceCents       int64         `json:"priceCents"`
	MediaBudgetCents int64         `json:"mediaBudgetCents"`
	Currency         string        `json:"currency"`
	DurationDays     int           `json:"durationDays"`
	MinReach         int64         `json:"minReach"`
	Creative         BoostCreative `json:"creative"`
	// PreviewURLs maps each format to its preview image (owner only).
	PreviewURLs      map[string]string `json:"previewUrls"`
	ReviewNote       string            `json:"reviewNote"`
	SellerApprovedAt *time.Time        `json:"sellerApprovedAt"`
	StaffApprovedAt  *time.Time        `json:"staffApprovedAt"`
	// CanEdit and CanApprove and CanCancel say which seller actions apply now.
	CanEdit    bool       `json:"canEdit"`
	CanApprove bool       `json:"canApprove"`
	CanCancel  bool       `json:"canCancel"`
	StartsAt   *time.Time `json:"startsAt"`
	EndsAt     *time.Time `json:"endsAt"`
	// DaysLeft is whole days until EndsAt while running or paused.
	DaysLeft      *int               `json:"daysLeft"`
	PausedSeconds int64              `json:"pausedSeconds"`
	EndedAt       *time.Time         `json:"endedAt"`
	EndReason     string             `json:"endReason"`
	SpendCents    int64              `json:"spendCents"`
	Impressions   int64              `json:"impressions"`
	Reach         int64              `json:"reach"`
	Clicks        int64              `json:"clicks"`
	LastSyncedAt  *time.Time         `json:"lastSyncedAt"`
	Daily         []BoostDay         `json:"daily"`
	During        *BoostWindowCounts `json:"during"`
	// RefundCents is the refund the system flagged (0 when none).
	RefundCents       int64      `json:"refundCents"`
	RefundReason      string     `json:"refundReason"`
	RefundFlaggedAt   *time.Time `json:"refundFlaggedAt"`
	RefundIssuedAt    *time.Time `json:"refundIssuedAt"`
	RefundIssuedCents int64      `json:"refundIssuedCents"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// StudioBoost is the Boost card on a Studio listing page.
type StudioBoost struct {
	Current     *Boost           `json:"current"`
	History     []Boost          `json:"history"`
	Packages    []BoostPackage   `json:"packages"`
	Eligibility BoostEligibility `json:"eligibility"`
}

// BoostTargeting is platform_settings.boost_targeting, as staff (and phase C) use it.
type BoostTargeting struct {
	Countries  []string                    `json:"countries"`
	AgeMin     int                         `json:"ageMin"`
	ByCategory map[string]BoostInterestSet `json:"byCategory"`
}

// BoostInterestSet is one category's interests.
type BoostInterestSet struct {
	Interests []string `json:"interests"`
}

// BoostTargetingView is the targeting one boost will use.
type BoostTargetingView struct {
	Countries []string `json:"countries"`
	AgeMin    int      `json:"ageMin"`
	Interests []string `json:"interests"`
	// RemovedCountries were in the setting but are sanctioned, so never targeted.
	RemovedCountries   []string `json:"removedCountries"`
	SpecialAdCategory  *string  `json:"specialAdCategory"`
	LandingURL         string   `json:"landingUrl"`
	CampaignName       string   `json:"campaignName"`
	LifetimeBudgetText string   `json:"lifetimeBudgetText"`
}

// AdminBoost is a boost in the staff queue.
type AdminBoost struct {
	Boost
	SellerID      uuid.UUID      `json:"sellerId"`
	SellerName    string         `json:"sellerName"`
	ListingName   string         `json:"listingName"` // the real name: staff see it
	ListingStatus string         `json:"listingStatus"`
	ListingPath   string         `json:"listingPath"`
	StaffApprover string         `json:"staffApprover"`
	Fulfilment    string         `json:"fulfilment"`
	External      map[string]any `json:"external"`
	BoostAgain    string         `json:"boostAgain"`
	// Tab is the admin tab the boost is listed under.
	Tab string `json:"tab"`
}

// AdminBoostDetail is one boost's admin page.
type AdminBoostDetail struct {
	AdminBoost
	Targeting BoostTargetingView `json:"targeting"`
	History   []BoostEvent       `json:"history"`
	Tasks     []StaffTask        `json:"tasks"`
	CanAct    bool               `json:"canAct"`
	// CopyWarnings flag ad text staff should look at again: a revenue claim
	// the listing can't make, or the real name while the NDA hides it. Seller
	// edits with these are refused; staff edits are allowed and flagged.
	CopyWarnings []string `json:"copyWarnings"`
	// Meta is the Marketing API state (phase C); nil for a boost staff run by hand.
	Meta *BoostMetaView `json:"meta"`
}

// BoostMetaView is a boost's state in Meta, for the admin page (32.C4).
type BoostMetaView struct {
	// Configured is whether the Marketing API credentials are set now.
	Configured  bool   `json:"configured"`
	AccountID   string `json:"accountId"`
	CampaignID  string `json:"campaignId"`
	AdSetID     string `json:"adSetId"`
	CreativeID  string `json:"creativeId"`
	AdID        string `json:"adId"`
	CampaignURL string `json:"campaignUrl"`
	AdSetURL    string `json:"adSetUrl"`
	AdURL       string `json:"adUrl"`
	// DesiredStatus is what the lifecycle wants (active | paused | stopped);
	// AppliedStatus what was last set in Meta; EffectiveStatus what Meta reports.
	DesiredStatus   string     `json:"desiredStatus"`
	AppliedStatus   string     `json:"appliedStatus"`
	EffectiveStatus string     `json:"effectiveStatus"`
	ReviewFeedback  string     `json:"reviewFeedback"`
	LastError       string     `json:"lastError"`
	Attempts        int        `json:"attempts"`
	NextAttemptAt   *time.Time `json:"nextAttemptAt"`
	GaveUpAt        *time.Time `json:"gaveUpAt"`
	StatsFrozenAt   *time.Time `json:"statsFrozenAt"`
	Retries         int        `json:"retries"`
	CanRetry        bool       `json:"canRetry"`
	CanForceSync    bool       `json:"canForceSync"`
}

// BoostInterestID is a targeting interest resolved to Meta's id (cached in
// platform_settings.boost_interest_ids).
type BoostInterestID struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	ResolvedAt time.Time `json:"resolvedAt"`
}

// MetaAdsConnection is the Marketing API connection on /admin/integrations,
// from a cheap account read cached for five minutes.
type MetaAdsConnection struct {
	Configured bool     `json:"configured"`
	Missing    []string `json:"missing"`
	// OK is true when the account could be read with the token.
	OK               bool       `json:"ok"`
	Error            string     `json:"error"`
	AccountID        string     `json:"accountId"`
	AccountStatus    string     `json:"accountStatus"`
	Active           bool       `json:"active"`
	Currency         string     `json:"currency"`
	AmountSpentCents int64      `json:"amountSpentCents"`
	SpendCapCents    *int64     `json:"spendCapCents"`
	RemainingCents   *int64     `json:"remainingCents"`
	CheckedAt        *time.Time `json:"checkedAt"`
	ThrottledUntil   *time.Time `json:"throttledUntil"`
}

// BoostEvent is one audited change to a boost.
type BoostEvent struct {
	Action    string         `json:"action"`
	ActorName string         `json:"actorName"`
	Data      map[string]any `json:"data"`
	At        time.Time      `json:"at"`
}

// Admin boost tabs.
const (
	BoostTabToReview    = "to_review"
	BoostTabToLaunch    = "to_launch"
	BoostTabRunning     = "running"
	BoostTabNeedsRefund = "needs_refund"
	BoostTabDone        = "done"
)

// BoostTabs lists the tabs in order.
var BoostTabs = []string{BoostTabToReview, BoostTabToLaunch, BoostTabRunning, BoostTabNeedsRefund, BoostTabDone}

// BoostReport is the Boosts section of /admin/billing: the go/no-go numbers.
type BoostReport struct {
	PeriodDays int            `json:"periodDays"`
	ByStatus   map[string]int `json:"byStatus"`
	// Sold counts boosts paid for in the period.
	Sold int `json:"sold"`
	// Money in the period, per currency (boosts are sold in USD today).
	Currency           string `json:"currency"`
	GrossCents         int64  `json:"grossCents"`
	FeeRevenueCents    int64  `json:"feeRevenueCents"`
	MediaBudgetCents   int64  `json:"mediaBudgetCents"`
	MediaSpendCents    int64  `json:"mediaSpendCents"`
	RefundsFlagged     int    `json:"refundsFlagged"`
	RefundFlaggedCents int64  `json:"refundFlaggedCents"`
	RefundsIssued      int    `json:"refundsIssued"`
	RefundIssuedCents  int64  `json:"refundIssuedCents"`
	Clicks             int64  `json:"clicks"`
	PaidViews          int    `json:"paidViews"`
	// CostPerClickCents and CostPerPaidViewCents are null without clicks or views.
	CostPerClickCents    *int64 `json:"costPerClickCents"`
	CostPerPaidViewCents *int64 `json:"costPerPaidViewCents"`
	// Repeat buyers and the "would you boost again" answers.
	RepeatSellers int `json:"repeatSellers"`
	Sellers       int `json:"sellers"`
	AgainYes      int `json:"againYes"`
	AgainNo       int `json:"againNo"`
}
