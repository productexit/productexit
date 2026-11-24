package models

import (
	"time"

	"github.com/google/uuid"
)

// Studio pipeline columns.
const (
	ColumnBuilding    = "building"
	ColumnPreRevenue  = "pre_revenue"
	ColumnPostRevenue = "post_revenue"
	ColumnListed      = "listed"
)

// Readiness checklist item keys. connect_repo, code_scan, and runbook are
// kept so older responses still parse; Readiness no longer emits them.
// verify_revenue is omitted for pre-revenue products.
const (
	ReadyRepo          = "connect_repo"
	ReadyCodeScan      = "code_scan"
	ReadyRevenue       = "verify_revenue"
	ReadyDomain        = "verify_domain"
	ReadyRunbook       = "runbook"
	ReadyAccounts      = "accounts"
	ReadyListingCopy   = "listing_copy"
	ReadyPrice         = "asking_price"
	ReadyHandoverTerms = "handover_terms"
)

// ReadinessItem is one step on the "Ready to list?" checklist.
type ReadinessItem struct {
	Key    string `json:"key"`
	Done   bool   `json:"done"`
	Detail string `json:"detail"`
}

// StudioProductCard is a product in the Studio pipeline.
type StudioProductCard struct {
	ID               uuid.UUID       `json:"id"`
	Name             string          `json:"name"`
	Tagline          string          `json:"tagline"`
	Stage            string          `json:"stage"`
	Column           string          `json:"column"`
	ReadyCount       int             `json:"readyCount"`
	ReadyTotal       int             `json:"readyTotal"`
	CommitCount      *int            `json:"commitCount"`
	MRRCents         *int64          `json:"mrrCents"`
	PayingCustomers  *int            `json:"payingCustomers"`
	Traction         *TractionSignal `json:"traction"`
	ListingStatus    *string         `json:"listingStatus"`
	ListingType      *string         `json:"listingType"`
	AskingPriceCents *int64          `json:"askingPriceCents"`
	CurrentBidCents  *int64          `json:"currentBidCents"`
	BidCount         int             `json:"bidCount"`
	EndsAt           *time.Time      `json:"endsAt"`
	PendingOffers    int             `json:"pendingOffers"`
	ActiveDealID     *uuid.UUID      `json:"activeDealId"`
	// DeleteBlockedReason is empty when the product can be deleted, else why not.
	DeleteBlockedReason string `json:"deleteBlockedReason"`
}

// DomainChallenge is the TXT record a seller publishes to prove they control
// a domain. It is cleared once the check passes.
type DomainChallenge struct {
	Domain      string    `json:"domain"`
	RecordHost  string    `json:"recordHost"`
	RecordType  string    `json:"recordType"`
	RecordValue string    `json:"recordValue"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// Source is a connected data source in the Studio.
type Source struct {
	Kind         string     `json:"kind"`
	ExternalRef  string     `json:"externalRef"`
	ConnectedAt  time.Time  `json:"connectedAt"`
	LastSyncedAt *time.Time `json:"lastSyncedAt"`
}

// StudioListing is the seller-editable part of a listing.
type StudioListing struct {
	ID               uuid.UUID  `json:"id"`
	Status           string     `json:"status"`
	ListingType      string     `json:"listingType"`
	AskingPriceCents int64      `json:"askingPriceCents"` // fixed price, or the auction's starting bid
	Currency         string     `json:"currency"`
	PriceConfirmedAt *time.Time `json:"priceConfirmedAt"`
	// Auction settings and state (seller-only: includes the reserve).
	ReservePriceCents  *int64     `json:"reservePriceCents"`
	AuctionDays        *int       `json:"auctionDays"`
	EndsAt             *time.Time `json:"endsAt"`
	CurrentBidCents    *int64     `json:"currentBidCents"`
	BidCount           int        `json:"bidCount"`
	SaleReason         string     `json:"saleReason"`
	Inclusions         []string   `json:"inclusions"`
	SupportDays        *int       `json:"supportDays"`
	NonCompeteMonths   *int       `json:"nonCompeteMonths"`
	HandoverSignedAt   *time.Time `json:"handoverSignedAt"`
	HandoverSignedName string     `json:"handoverSignedName"`
	// Moderation: why staff removed it, what a reviewer asked to change, and
	// when it entered the review queue.
	RemovedAt     *time.Time `json:"removedAt"`
	RemovalReason string     `json:"removalReason"`
	ReviewNote    string     `json:"reviewNote"`
	SubmittedAt   *time.Time `json:"submittedAt"`
	// Buyer requirements. Locked with the price: not editable once the listing is live.
	RequireVerifiedIdentity bool `json:"requireVerifiedIdentity"`
	RequireProofOfFunds     bool `json:"requireProofOfFunds"`
}

// StudioListingRow is one of the seller's listings, live or past, on the
// Studio Listings page. Seller-only: it includes the auction reserve.
type StudioListingRow struct {
	ID                uuid.UUID  `json:"id"`
	ProductID         uuid.UUID  `json:"productId"`
	ProductName       string     `json:"productName"`
	Status            string     `json:"status"`
	ListingType       string     `json:"listingType"`
	AskingPriceCents  int64      `json:"askingPriceCents"` // fixed price, or the auction's starting bid
	Currency          string     `json:"currency"`
	ReservePriceCents *int64     `json:"reservePriceCents"`
	CurrentBidCents   *int64     `json:"currentBidCents"`
	BidCount          int        `json:"bidCount"`
	EndsAt            *time.Time `json:"endsAt"`
	PublishedAt       *time.Time `json:"publishedAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	PendingOffers     int        `json:"pendingOffers"`
	OfferCount        int        `json:"offerCount"`
	DealID            *uuid.UUID `json:"dealId"` // the listing's latest deal, if any
}

// ReceivedOffer is an offer on one of the seller's listings.
type ReceivedOffer struct {
	Offer
	ProductID        uuid.UUID    `json:"productId"`
	AskingPriceCents int64        `json:"askingPriceCents"`
	ListingStatus    string       `json:"listingStatus"`
	SupportDays      int          `json:"supportDays"`
	NonCompeteMonths int          `json:"nonCompeteMonths"`
	BuyerID          uuid.UUID    `json:"-"`
	Buyer            BuyerSummary `json:"buyer"`
}

// ProductStats are the numbers in the stats boxes on a listing, as the seller
// entered them (or as a connector reported them). Nil means "not shown".
type ProductStats struct {
	MRRCents             *int64           `json:"mrrCents"`
	TrailingRevenueCents *int64           `json:"trailingRevenueCents"`
	PayingCustomers      *int             `json:"payingCustomers"`
	ChurnBps             *int             `json:"churnBps"`
	NRRBps               *int             `json:"nrrBps"`
	MonthlyCostsCents    *int64           `json:"monthlyCostsCents"`
	StartedOn            string           `json:"startedOn"` // YYYY-MM-DD; drives the listing's age
	Traction             []TractionSignal `json:"traction"`
	// RevenueFromConnector is true when a connected revenue source supplies
	// the revenue numbers, so the seller's own entries are not what buyers see.
	RevenueFromConnector bool `json:"revenueFromConnector"`
}

// StudioProduct is the Studio detail panel for one product.
type StudioProduct struct {
	ID      uuid.UUID     `json:"id"`
	Name    string        `json:"name"`
	LogoURL string        `json:"logoUrl"`
	Stats   ProductStats  `json:"stats"`
	Images  []MediaImage  `json:"images"`
	Video   *MediaVideo   `json:"video"`
	Socials []SocialLink  `json:"socials"`
	Links   []LabeledLink `json:"links"`
	NDA     StudioNDA     `json:"nda"`
	// ContentEditable is false while a deal is in progress or an auction has
	// ended, when the listing text and stats are frozen.
	ContentEditable      bool             `json:"contentEditable"`
	Tagline              string           `json:"tagline"`
	Description          string           `json:"description"`
	Runbook              string           `json:"runbook"`
	Category             string           `json:"category"`
	BillingModel         string           `json:"billingModel"`
	Stage                string           `json:"stage"`
	Column               string           `json:"column"`
	TechStack            []string         `json:"techStack"`
	WebsiteURL           *string          `json:"websiteUrl"`
	MRRCents             *int64           `json:"mrrCents"`
	RevenueVerified      bool             `json:"revenueVerified"`
	Readiness            []ReadinessItem  `json:"readiness"`
	Sources              []Source         `json:"sources"`
	DomainChallenge      *DomainChallenge `json:"domainChallenge"`
	Services             []ProductService `json:"services"`
	NoThirdPartyAccounts bool             `json:"noThirdPartyAccounts"`
	Listing              *StudioListing   `json:"listing"`
	SuggestedPriceCents  int64            `json:"suggestedPriceCents"`
	Offers               []Offer          `json:"offers"`
	ActiveDealID         *uuid.UUID       `json:"activeDealId"`
	// DeleteBlockedReason is empty when the product can be deleted, else why not.
	DeleteBlockedReason string `json:"deleteBlockedReason"`
}

// AutofillDraft is what Sellbility could read from a product's website to
// pre-fill a new listing. Category and BillingModel are guesses and may be nil.
type AutofillDraft struct {
	WebsiteURL   string   `json:"websiteUrl"`
	Name         string   `json:"name"`
	Tagline      string   `json:"tagline"`
	Description  string   `json:"description"`
	Category     *string  `json:"category"`
	BillingModel *string  `json:"billingModel"`
	TechStack    []string `json:"techStack"`
}
