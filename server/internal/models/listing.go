package models

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

// Industry categories buyers filter by. "Other" is last on purpose.
const (
	CategoryAgriculture          = "agriculture"
	CategoryConstruction         = "construction"
	CategoryDeveloperTools       = "developer_tools"
	CategoryEcommerce            = "ecommerce"
	CategoryEducation            = "education"
	CategoryEnergy               = "energy"
	CategoryFinance              = "finance"
	CategoryFoodAndBeverage      = "food_and_beverage"
	CategoryGovernment           = "government"
	CategoryHealthcare           = "healthcare"
	CategoryHospitality          = "hospitality"
	CategoryHumanResources       = "human_resources"
	CategoryInsurance            = "insurance"
	CategoryLegal                = "legal"
	CategoryLogistics            = "logistics"
	CategoryManufacturing        = "manufacturing"
	CategoryMarketing            = "marketing"
	CategoryMedia                = "media"
	CategoryNonprofit            = "nonprofit"
	CategoryProductivity         = "productivity"
	CategoryProfessionalServices = "professional_services"
	CategoryRealEstate           = "real_estate"
	CategoryRetail               = "retail"
	CategorySecurity             = "security"
	CategoryOther                = "other"
)

// Categories lists every valid product category, in the order shown to buyers.
var Categories = []string{
	CategoryAgriculture, CategoryConstruction, CategoryDeveloperTools, CategoryEcommerce,
	CategoryEducation, CategoryEnergy, CategoryFinance, CategoryFoodAndBeverage,
	CategoryGovernment, CategoryHealthcare, CategoryHospitality, CategoryHumanResources,
	CategoryInsurance, CategoryLegal, CategoryLogistics, CategoryManufacturing,
	CategoryMarketing, CategoryMedia, CategoryNonprofit, CategoryProductivity,
	CategoryProfessionalServices, CategoryRealEstate, CategoryRetail, CategorySecurity,
	CategoryOther,
}

// Billing models.
const (
	BillingSubscription = "subscription"
	BillingUsageBased   = "usage_based"
	BillingSeatBased    = "seat_based"
	BillingOneTime      = "one_time"
	BillingNone         = "none" // free to use
)

// BillingModels lists every valid billing model.
var BillingModels = []string{BillingSubscription, BillingUsageBased, BillingSeatBased, BillingOneTime, BillingNone}

// Product stages.
const (
	StagePreRevenue  = "pre_revenue"
	StagePostRevenue = "post_revenue"
)

// Stages lists every valid product stage.
var Stages = []string{StagePreRevenue, StagePostRevenue}

// Listing statuses.
const (
	ListingDraft      = "draft"
	ListingPublished  = "published"
	ListingUnderOffer = "under_offer"
	ListingEnded      = "ended" // auction closed without a sale
	ListingSold       = "sold"
	ListingWithdrawn  = "withdrawn"
)

// Listing formats.
const (
	ListingTypeFixed   = "fixed_price"
	ListingTypeAuction = "auction"
)

// ListingTypes lists every listing format.
var ListingTypes = []string{ListingTypeFixed, ListingTypeAuction}

// AuctionSummary is the public bidding state of an auction listing. The
// reserve amount is never exposed to buyers, only whether it has been met.
type AuctionSummary struct {
	StartingBidCents int64      `json:"startingBidCents"`
	CurrentBidCents  *int64     `json:"currentBidCents"`
	BidCount         int        `json:"bidCount"`
	EndsAt           *time.Time `json:"endsAt"`
	ReserveMet       bool       `json:"reserveMet"`
}

// Verification kinds.
const (
	VerificationRevenue  = "revenue"
	VerificationCodeScan = "code_scan"
	VerificationDomain   = "domain"
	VerificationTraffic  = "traffic"
)

// LogoURL is the public path for a product logo, or empty when there is none.
// The version changes when the product does, so a new logo is not served stale.
func LogoURL(productID uuid.UUID, file string, updated time.Time) string {
	if file == "" {
		return ""
	}
	return "/api/v1/logos/" + productID.String() + "?v=" + updated.UTC().Format("20060102150405")
}

// Valid reports whether v is one of allowed.
func Valid(v string, allowed []string) bool { return slices.Contains(allowed, v) }

// TractionSignal is a pre-revenue traction number such as waitlist size.
type TractionSignal struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
}

// ListingSummary is the public marketplace card for a published listing.
type ListingSummary struct {
	ID uuid.UUID `json:"id"`
	// Path is the canonical address, /listings/<slug>-<shortId>.
	Path         string `json:"path"`
	Name         string `json:"name"`
	LogoURL      string `json:"logoUrl"`
	Tagline      string `json:"tagline"`
	Category     string `json:"category"`
	BillingModel string `json:"billingModel"`
	// AssetType is what is being sold; Channel is set only for a social channel.
	AssetType        string           `json:"assetType"`
	Channel          *ListingChannel  `json:"channel"`
	Stage            string           `json:"stage"`
	TechStack        []string         `json:"techStack"`
	ListingType      string           `json:"listingType"`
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
	// DomainUnverified is true when the seller has no verifiable domain (extension, app, API).
	DomainUnverified bool `json:"domainUnverified"`
	// NDARequired is true when some details show only after a signed NDA.
	NDARequired bool `json:"ndaRequired"`
	// Status is the listing's state. Marketplace results are always published;
	// a watchlist also holds sold and withdrawn ones.
	Status string `json:"status"`
	// EarlyAccess is true while the listing is shown to members only.
	EarlyAccess bool `json:"earlyAccess"`
	// Plan is the seller's paid plan, shown as a badge.
	Plan string `json:"plan"`
	// Featured is true only in the featured strip, where the card must say so.
	Featured bool `json:"featured"`
	// DisplayPriceCents is PriceNow converted into the viewer's currency, set only when the
	// request named one and a rate is known. Always approximate.
	DisplayPriceCents *int64 `json:"displayPriceCents"`
	DisplayCurrency   string `json:"displayCurrency,omitempty"`
}

// PriceNow is what a buyer would pay now: the fixed price, or an auction's current
// bid (its starting bid before anyone bids). It matches the marketplace price SQL.
func (s ListingSummary) PriceNow() int64 {
	if s.Auction != nil && s.Auction.CurrentBidCents != nil {
		return *s.Auction.CurrentBidCents
	}
	return s.AskingPriceCents
}

// TechStackCount is a marketplace facet: how many published listings use a technology.
type TechStackCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}
