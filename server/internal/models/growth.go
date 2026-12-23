package models

import (
	"time"

	"github.com/google/uuid"
)

// Reasons a buyer can give for not being interested in an invitation.
const (
	DeclinePrice     = "price"
	DeclineCategory  = "category"
	DeclineRevenue   = "revenue"
	DeclineTech      = "tech"
	DeclineNotBuying = "not_buying"
	DeclineOther     = "other"
)

// DeclineReasons lists every reason, in the order shown.
var DeclineReasons = []string{DeclinePrice, DeclineCategory, DeclineRevenue, DeclineTech, DeclineNotBuying, DeclineOther}

// Invitation limits.
const (
	MaxInvitationsPerListing = 20
	MaxInvitationsPerWeek    = 5
)

// ReasonCount is how many invited buyers gave one reason.
type ReasonCount struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// ListingMatchSummary is what a seller sees about matched buyers: counts only.
type ListingMatchSummary struct {
	ListingID uuid.UUID `json:"listingId"`
	// Matched is how many buyers' profiles or saved searches fit the listing.
	Matched int `json:"matched"`
	// Invitable is how many of them can be invited now.
	Invitable int `json:"invitable"`
	Invited   int `json:"invited"`
	// Remaining is how many more invitations this listing may send.
	Remaining      int           `json:"remaining"`
	Declined       int           `json:"declined"`
	DeclineReasons []ReasonCount `json:"declineReasons"`
	// EarlyAccess is true while only Pro buyers can see, and so be invited to, the listing.
	EarlyAccess bool `json:"earlyAccess"`
}

// Invitation is one invitation as the buyer sees it: the listing and nothing about the seller.
type Invitation struct {
	ID            uuid.UUID      `json:"id"`
	CreatedAt     time.Time      `json:"createdAt"`
	DeclinedAt    *time.Time     `json:"declinedAt"`
	DeclineReason *string        `json:"declineReason"`
	Listing       ListingSummary `json:"listing"`
}

// ScopeListingsRead lets an API key read published listings.
const ScopeListingsRead = "listings:read"

// APIKey is a partner's key as admins see it. The key itself is never stored.
type APIKey struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Owner string    `json:"owner"`
	// Prefix is the start of the key, to tell keys apart.
	Prefix string   `json:"prefix"`
	Scopes []string `json:"scopes"`
	// RateLimit is requests per hour.
	RateLimit  int        `json:"rateLimit"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
}

// PublicAPIListing is a listing in the partner API: the summary an anonymous
// visitor sees, already masked by any NDA, with a link back to Product Exit.
type PublicAPIListing struct {
	ID uuid.UUID `json:"id"`
	// URL is the canonical page on Product Exit. Partners link to it.
	URL              string           `json:"url"`
	Name             string           `json:"name"`
	Tagline          string           `json:"tagline"`
	Category         string           `json:"category"`
	AssetType        string           `json:"assetType"`
	BillingModel     string           `json:"billingModel"`
	Stage            string           `json:"stage"`
	TechStack        []string         `json:"techStack"`
	ListingType      string           `json:"listingType"`
	Status           string           `json:"status"`
	AskingPriceCents int64            `json:"askingPriceCents"`
	Auction          *AuctionSummary  `json:"auction"`
	Currency         string           `json:"currency"`
	PublishedAt      time.Time        `json:"publishedAt"`
	AgeMonths        int              `json:"ageMonths"`
	MRRCents         *int64           `json:"mrrCents"`
	PayingCustomers  *int             `json:"payingCustomers"`
	Traction         []TractionSignal `json:"traction"`
	RevenueVerified  bool             `json:"revenueVerified"`
	CodeScanPassed   bool             `json:"codeScanPassed"`
	DomainUnverified bool             `json:"domainUnverified"`
	NDARequired      bool             `json:"ndaRequired"`
}
