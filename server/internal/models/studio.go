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
// verify_revenue is optional, and omitted for pre-revenue products.
const (
	ReadyRepo     = "connect_repo"
	ReadyCodeScan = "code_scan"
	ReadyRevenue  = "verify_revenue"
	// ReadyRevenueSource is the recommended (optional) step for pre-revenue products.
	ReadyRevenueSource = "connect_revenue_source"
	ReadyDomain        = "verify_domain"
	ReadyRunbook       = "runbook"
	ReadyAccounts      = "accounts"
	ReadyListingCopy   = "listing_copy"
	ReadyPrice         = "asking_price"
	ReadyHandoverTerms = "handover_terms"
	// Social channels only.
	ReadyChannelDetails = "channel_details"
	ReadyChannelReview  = "channel_revenue_review"
)

// NoDomainKinds are the reasons a product has no domain to verify (F-28).
const (
	NoDomainBrowserExtension = "browser_extension"
	NoDomainMobileApp        = "mobile_app"
	NoDomainAPIOnly          = "api_only"
	NoDomainOther            = "other"
)

// NoDomainKinds lists every valid kind.
var NoDomainKinds = []string{NoDomainBrowserExtension, NoDomainMobileApp, NoDomainAPIOnly, NoDomainOther}

// ReadinessItem is one step on the "Ready to list?" checklist.
type ReadinessItem struct {
	Key    string `json:"key"`
	Done   bool   `json:"done"`
	Detail string `json:"detail"`
	// Optional items are recommended: they don't count towards publishing.
	Optional bool `json:"optional"`
}

// StudioProductCard is a product in the Studio pipeline.
type StudioProductCard struct {
	ID               uuid.UUID       `json:"id"`
	Name             string          `json:"name"`
	Tagline          string          `json:"tagline"`
	AssetType        string          `json:"assetType"`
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
	// Currency is the listing's, which every other amount here is in; null until the product has a listing.
	Currency *string `json:"currency"`
	SaleFigures
	BidCount      int        `json:"bidCount"`
	EndsAt        *time.Time `json:"endsAt"`
	PendingOffers int        `json:"pendingOffers"`
	// Traffic is the last week of views and watchers; null until the product has a listing.
	Traffic      *ListingTraffic `json:"traffic"`
	ActiveDealID *uuid.UUID      `json:"activeDealId"`
	// DeleteBlockedReason is empty when the product can be deleted, else why not.
	DeleteBlockedReason string `json:"deleteBlockedReason"`
}

// SaleFigures is what the seller's own completed sale brought in. Set only in
// the seller's archive: the listing there holds what was asked, not agreed.
type SaleFigures struct {
	SalePriceCents *int64  `json:"salePriceCents"`
	SaleCurrency   *string `json:"saleCurrency"`
}

// DomainChallenge is what a seller publishes to prove they control a domain:
// either the TXT record or the meta tag. It is cleared once the check passes.
type DomainChallenge struct {
	Domain      string    `json:"domain"`
	RecordHost  string    `json:"recordHost"`
	RecordType  string    `json:"recordType"`
	RecordValue string    `json:"recordValue"`
	MetaTag     string    `json:"metaTag"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// Source is a connected data source in the Studio.
type Source struct {
	Kind         string     `json:"kind"`
	ExternalRef  string     `json:"externalRef"`
	ConnectedAt  time.Time  `json:"connectedAt"`
	LastSyncedAt *time.Time `json:"lastSyncedAt"`
	// SyncStatus is idle | syncing | error for revenue connectors, "" otherwise.
	SyncStatus     string     `json:"syncStatus"`
	SyncNote       string     `json:"syncNote"`
	DisconnectedAt *time.Time `json:"disconnectedAt"`
	// PromptDisconnect asks the seller to disconnect a revenue source after the sale.
	PromptDisconnect bool `json:"promptDisconnect"`
	// HeldForEarnout is a sold product's seller connector that still imports
	// because an earnout measurement needs it (F-19).
	HeldForEarnout bool `json:"heldForEarnout"`
	// RetiredAt is when the connector was disconnected automatically after a sale.
	RetiredAt *time.Time `json:"retiredAt"`
	// SellerHeld is a revenue connector made before the product changed hands:
	// the former owner's credential, never shown to the new owner.
	SellerHeld bool `json:"-"`
}

// RevenueHandover is the new owner's view of the revenue feed after a sale
// (F-19). The seller's token is never theirs; they connect their own account.
type RevenueHandover struct {
	TransferredAt time.Time `json:"transferredAt"`
	// SellerFeedKinds are the seller's connectors still importing for an earnout.
	SellerFeedKinds []string `json:"sellerFeedKinds"`
	// EarnoutLastMeasureOn is the last pending earnout measurement, if any.
	EarnoutLastMeasureOn *time.Time `json:"earnoutLastMeasureOn"`
	// ConnectPrompt asks the owner to connect their own revenue account.
	ConnectPrompt bool `json:"connectPrompt"`
	// ImportFrom is the first month the owner's connector writes; earlier
	// months keep the seller's figures.
	ImportFrom time.Time `json:"importFrom"`
}

// StudioListing is the seller-editable part of a listing.
type StudioListing struct {
	ID               uuid.UUID `json:"id"`
	Status           string    `json:"status"`
	ListingType      string    `json:"listingType"`
	AskingPriceCents int64     `json:"askingPriceCents"` // fixed price, or the auction's starting bid
	// SaleTypesAccepted are asset, share or both (epic 28.1).
	SaleTypesAccepted []string   `json:"saleTypesAccepted"`
	Currency          string     `json:"currency"`
	PriceConfirmedAt  *time.Time `json:"priceConfirmedAt"`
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
	// ProofTier is the lowest proof-of-funds tier that covers the price,
	// converted to US dollars. Set on the Studio product page only.
	ProofTier string `json:"proofTier"`
	// UseLOI sends every accepted offer through a letter of intent, whatever the price.
	UseLOI bool `json:"useLoi"`
	// Plan is the listing's paid plan (basic when none, or after a refund).
	// PlanFeeBps is the success fee it sets; nil means the platform's.
	Plan       string `json:"plan"`
	PlanFeeBps *int   `json:"planFeeBps"`
	// FeeBps is the success fee a deal on this listing records: 0 when the
	// seller's fee is waived, else the managed-sale rate, else the plan's, else
	// the platform's.
	FeeBps int `json:"feeBps"`
	// PublicAt is when non-members can see the live listing; in the future while
	// it is in early access. EarlyAccessOptOut skips early access.
	PublicAt          *time.Time `json:"publicAt"`
	EarlyAccessOptOut bool       `json:"earlyAccessOptOut"`
	// SocialAutopostOptOut keeps the listing off Product Exit's Facebook Page
	// and X account (epic 32). Editable on a draft and while live.
	SocialAutopostOptOut bool `json:"socialAutopostOptOut"`
	// SocialPosting is nil when Product Exit won't post this listing anywhere
	// (posting off, no network configured, or a plan that doesn't qualify), so
	// the opt-out isn't offered for something that can't happen.
	SocialPosting *SocialPosting `json:"socialPosting"`
	// UnderLOI is true while exclusivity on the listing's deal is still running.
	UnderLOI bool `json:"underLoi"`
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
	// UseLOI is the listing's flag, so the seller knows accepting opens an LOI.
	UseLOI bool `json:"useLoi"`
	// FeeBps is the success fee a deal from this offer will record: 0 when the
	// seller's fee is waived, else the listing's plan or managed-sale rate,
	// else the platform's.
	FeeBps int `json:"feeBps"`
	// SaleType is asset or share: what the buyer's offer is for.
	SaleType string `json:"saleType"`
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
	// Optional self-reported extras behind the expanded SaaS metrics.
	ChurnedMRRCents     *int64 `json:"churnedMrrCents"`
	NewCustomers        *int   `json:"newCustomers"`
	MarketingSpendCents *int64 `json:"marketingSpendCents"`
	// Discrepancy is set when the seller's own current MRR differs from the
	// connector's by more than 10%; buyers see the connector's figure.
	Discrepancy *RevenueDiscrepancy `json:"discrepancy"`
}

// RevenueDiscrepancy compares the seller's MRR with the connector's.
type RevenueDiscrepancy struct {
	SelfReportedMRRCents int64 `json:"selfReportedMrrCents"`
	ConnectorMRRCents    int64 `json:"connectorMrrCents"`
	DiffBps              int   `json:"diffBps"`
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
	// ContentEditable is false while a deal is in progress, after an auction has
	// ended, after a removal, or after the product is sold. The listing text
	// and stats are frozen then.
	ContentEditable bool   `json:"contentEditable"`
	Tagline         string `json:"tagline"`
	Description     string `json:"description"`
	Runbook         string `json:"runbook"`
	Category        string `json:"category"`
	BillingModel    string `json:"billingModel"`
	// AssetType is what is being sold. Channel and ChannelReview are set only for
	// a social channel, once the seller has filled them in.
	AssetType       string           `json:"assetType"`
	Channel         *ChannelDetails  `json:"channel"`
	ChannelReview   *ChannelReview   `json:"channelReview"`
	Stage           string           `json:"stage"`
	Column          string           `json:"column"`
	TechStack       []string         `json:"techStack"`
	WebsiteURL      *string          `json:"websiteUrl"`
	MRRCents        *int64           `json:"mrrCents"`
	RevenueVerified bool             `json:"revenueVerified"`
	Readiness       []ReadinessItem  `json:"readiness"`
	Sources         []Source         `json:"sources"`
	DomainChallenge *DomainChallenge `json:"domainChallenge"`
	// NoDomainKind is why the product has no domain to verify; null when it claims one.
	NoDomainKind         *string          `json:"noDomainKind"`
	Services             []ProductService `json:"services"`
	NoThirdPartyAccounts bool             `json:"noThirdPartyAccounts"`
	Listing              *StudioListing   `json:"listing"`
	SaleFigures
	SuggestedPriceCents int64 `json:"suggestedPriceCents"`
	// SuggestedRange is the valuation model's range for the stored metrics; nil without revenue.
	SuggestedRange *SuggestedRange `json:"suggestedRange"`
	Offers         []Offer         `json:"offers"`
	ActiveDealID   *uuid.UUID      `json:"activeDealId"`
	// DeleteBlockedReason is empty when the product can be deleted, else why not.
	DeleteBlockedReason string `json:"deleteBlockedReason"`
	// RevenueHandover is set for the owner of a product bought on Product
	// Exit; nil otherwise and in the seller's archive.
	RevenueHandover *RevenueHandover `json:"revenueHandover"`
}

// AutofillDraft is what Product Exit could read from a product's website to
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

// SuggestedRange is a data-based price range for a product.
type SuggestedRange struct {
	LowCents  int64             `json:"lowCents"`
	MidCents  int64             `json:"midCents"`
	HighCents int64             `json:"highCents"`
	Factors   []ValuationFactor `json:"factors"`
	// Verified is true when the figures come from a connector.
	Verified bool `json:"verified"`
}

// ValuationFactor is one adjustment to the valuation multiple.
type ValuationFactor struct {
	Label string  `json:"label"`
	Delta float64 `json:"delta"`
}

// ValuationLead is someone who asked the public calculator for a report.
// Admins only; it holds an email address.
type ValuationLead struct {
	ID               uuid.UUID  `json:"id"`
	Email            string     `json:"email"`
	Inputs           any        `json:"inputs"`
	Result           any        `json:"result"`
	ConsentMarketing bool       `json:"consentMarketing"`
	CreatedAt        time.Time  `json:"createdAt"`
	ConvertedUserID  *uuid.UUID `json:"convertedUserId"`
}
