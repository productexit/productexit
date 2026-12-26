package models

import (
	"time"

	"github.com/google/uuid"
)

// StageBuilding is a Studio-only stage: tracked, but not yet listable.
const StageBuilding = "building"

// ProductStages are every stage a product can be in (Stages are the listable ones).
var ProductStages = []string{StageBuilding, StagePreRevenue, StagePostRevenue}

// MRRPoint is one month of revenue history.
type MRRPoint struct {
	Period   string `json:"period"` // YYYY-MM-DD, first of the month
	MRRCents int64  `json:"mrrCents"`
	// Verified is true when a connector supplied the month.
	Verified     bool  `json:"verified"`
	RevenueCents int64 `json:"revenueCents"`
	// The MRR movement of the month; nil when the source can't tell.
	NewMRRCents         *int64 `json:"newMrrCents"`
	ExpansionMRRCents   *int64 `json:"expansionMrrCents"`
	ContractionMRRCents *int64 `json:"contractionMrrCents"`
	ChurnedMRRCents     *int64 `json:"churnedMrrCents"`
}

// Caveat codes explain how a connector's MRR history is built. The client maps
// each to plain text.
const (
	MRRCaveatCurrentSubscriptions = "rebuilt_from_current_subscriptions" // Stripe, Dodo Payments
	MRRCaveatDiscountsNotApplied  = "discounts_not_subtracted"           // Paddle
	MRRCaveatCurrentVariantPrices = "current_variant_prices"             // Lemon Squeezy
)

// MRRCaveat lists the known limits of one connector's figures on a listing.
// Note is the connector's own sync note (system text), when it has one.
type MRRCaveat struct {
	Source string   `json:"source"` // stripe | paddle | lemon_squeezy | dodo_payments
	Codes  []string `json:"codes"`
	Note   string   `json:"note"`
}

// MRRCaveatCodes returns the codes that apply to a connector kind.
func MRRCaveatCodes(source string) []string {
	switch source {
	case "stripe", "dodo_payments":
		return []string{MRRCaveatCurrentSubscriptions}
	case "paddle":
		return []string{MRRCaveatDiscountsNotApplied}
	case "lemon_squeezy":
		return []string{MRRCaveatCurrentVariantPrices}
	default:
		return []string{}
	}
}

// SaaSMetric is one derived ratio on a listing (see internal/saasmetrics).
// Value is in basis points or cents by Unit. NA means defined but not
// computable for this product, such as LTV with zero churn.
type SaaSMetric struct {
	Key    string `json:"key"`
	Unit   string `json:"unit"`
	Value  int64  `json:"value"`
	Source string `json:"source"` // verified | self_reported | partial
	NA     bool   `json:"na"`
}

// ListingMetrics are the headline numbers on a listing.
type ListingMetrics struct {
	MRRCents             *int64     `json:"mrrCents"`
	TrailingRevenueCents *int64     `json:"trailingRevenueCents"`
	PayingCustomers      *int       `json:"payingCustomers"`
	ChurnBps             *int       `json:"churnBps"`
	NRRBps               *int       `json:"nrrBps"`
	MonthlyCostsCents    *int64     `json:"monthlyCostsCents"`
	RevenueSource        string     `json:"revenueSource"` // self_reported | stripe | paddle | lemon_squeezy | dodo_payments | ""
	RevenueSyncedAt      *time.Time `json:"revenueSyncedAt"`
	// RevenueVerifiedUntil is set when the connector was disconnected: the
	// verified figures stop at that date.
	RevenueVerifiedUntil *time.Time `json:"revenueVerifiedUntil"`
}

// TrafficMonth is one month of verified site traffic.
type TrafficMonth struct {
	Period    time.Time `json:"period"`
	Visitors  int64     `json:"visitors"`
	Pageviews int64     `json:"pageviews"`
}

// VerifiedTraffic is the verified traffic card: monthly visitors and pageviews
// imported from the seller's analytics, oldest first.
type VerifiedTraffic struct {
	Source   string         `json:"source"` // plausible
	Months   []TrafficMonth `json:"months"`
	SyncedAt *time.Time     `json:"syncedAt"`
	// VerifiedUntil is set after a disconnect: the figures stop at that date.
	VerifiedUntil *time.Time `json:"verifiedUntil"`
}

// Verification is a platform check on a product.
type Verification struct {
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Detail     string     `json:"detail"`
	VerifiedAt *time.Time `json:"verifiedAt"`
}

// Language is a share of the repository's code.
type Language struct {
	Name     string `json:"name"`
	ShareBps int    `json:"shareBps"`
}

// ProductService is a third-party account that transfers with a product.
type ProductService struct {
	Layer            string `json:"layer"`
	Service          string `json:"service"`
	TransfersAs      string `json:"transfersAs"`
	MonthlyCostCents *int64 `json:"monthlyCostCents"`
	CostNote         string `json:"costNote"`
}

// ListingTech is the "Tech & infrastructure" section.
type ListingTech struct {
	CommitCount     *int             `json:"commitCount"`
	TestCoverageBps *int             `json:"testCoverageBps"`
	CodeScanPassed  bool             `json:"codeScanPassed"`
	Languages       []Language       `json:"languages"`
	Services        []ProductService `json:"services"`
	// Code is the GitHub-verified code card; null until a repository is linked.
	Code *ListingCode `json:"code"`
}

// PublicSeller is what buyers see about a seller. Never includes contact details.
type PublicSeller struct {
	// ID is the seller's account, or the listing's id while NameHidden.
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
	// NameHidden is true while the NDA hides who the seller is from the visitor.
	NameHidden       bool      `json:"nameHidden"`
	Headline         string    `json:"headline"`
	MemberSince      time.Time `json:"memberSince"`
	ProductsSold     int       `json:"productsSold"`
	IdentityVerified bool      `json:"identityVerified"`
	BackgroundClear  bool      `json:"backgroundClear"`
	AvatarURL        string    `json:"avatarUrl"`
	// RatingAverage is null until the seller has a visible review.
	RatingAverage *float64 `json:"ratingAverage"`
	RatingCount   int      `json:"ratingCount"`
}

// ListingViewer describes the signed-in visitor's relation to a listing.
type ListingViewer struct {
	IsSeller     bool       `json:"isSeller"`
	PendingOffer *OfferRef  `json:"pendingOffer"`
	DealID       *uuid.UUID `json:"dealId"`
	// ProductID is the Studio id, set only for the seller so they can open the editor.
	ProductID *uuid.UUID `json:"productId"`
	// Watching is true when the visitor has the listing on their watchlist.
	Watching bool `json:"watching"`
}

// OfferRef is a minimal reference to an offer.
type OfferRef struct {
	ID          uuid.UUID `json:"id"`
	AmountCents int64     `json:"amountCents"`
	CreatedAt   time.Time `json:"createdAt"`
	// ProposedBy is who made this offer; Awaiting is who must answer it.
	// After a seller's counter the buyer is the one to respond.
	ProposedBy     string     `json:"proposedBy"`
	Awaiting       string     `json:"awaiting"`
	Message        string     `json:"message"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	InspectionDays *int       `json:"inspectionDays"`
	SupportDays    *int       `json:"supportDays"`
	TermsNote      string     `json:"termsNote"`
	Round          int        `json:"round"`
}

// BidView is one entry in an auction's public bid history. Bidders are
// shown by alias ("Bidder 2"); IsViewer marks the visitor's own bids.
type BidView struct {
	Alias       string    `json:"alias"`
	AmountCents int64     `json:"amountCents"`
	CreatedAt   time.Time `json:"createdAt"`
	IsViewer    bool      `json:"isViewer"`
}

// Auction viewer states.
const (
	BidderNone    = "none"
	BidderLeading = "leading"
	BidderOutbid  = "outbid"
)

// AuctionDetail is the auction panel on a listing page.
type AuctionDetail struct {
	AuctionSummary
	Open            bool      `json:"open"`
	MinNextBidCents int64     `json:"minNextBidCents"`
	Bids            []BidView `json:"bids"`
	ViewerStatus    string    `json:"viewerStatus"` // none | leading | outbid
}

// ListingDetail is the public listing page.
type ListingDetail struct {
	// ProductID is internal; it only reaches the client through ListingViewer for the seller.
	ProductID uuid.UUID `json:"-"`
	ID        uuid.UUID `json:"id"`
	// Path is the canonical address, /listings/<slug>-<shortId>.
	Path   string `json:"path"`
	Status string `json:"status"`
	// Plan is the seller's paid plan, shown as a badge.
	Plan string `json:"plan"`
	// DomainUnverified is true when the seller has no verifiable domain (extension, app, API).
	DomainUnverified bool          `json:"domainUnverified"`
	Name             string        `json:"name"`
	LogoURL          string        `json:"logoUrl"`
	Images           []MediaImage  `json:"images"`
	Video            *MediaVideo   `json:"video"`
	Socials          []SocialLink  `json:"socials"`
	Links            []LabeledLink `json:"links"`
	Tagline          string        `json:"tagline"`
	Description      string        `json:"description"`
	SaleReason       string        `json:"saleReason"`
	Category         string        `json:"category"`
	BillingModel     string        `json:"billingModel"`
	// AssetType is what is being sold; Channel is set only for a social channel.
	AssetType        string          `json:"assetType"`
	Channel          *ListingChannel `json:"channel"`
	Stage            string          `json:"stage"`
	TechStack        []string        `json:"techStack"`
	ListingType      string          `json:"listingType"`
	AskingPriceCents int64           `json:"askingPriceCents"`
	// SaleTypesAccepted are the sale types the seller takes: asset, share or both (epic 28.1).
	SaleTypesAccepted []string       `json:"saleTypesAccepted"`
	Auction           *AuctionDetail `json:"auction"`
	Currency          string         `json:"currency"`
	// DisplayPriceCents and DisplayCurrency are the asking price in the viewer's currency, when requested.
	DisplayPriceCents *int64         `json:"displayPriceCents"`
	DisplayCurrency   string         `json:"displayCurrency,omitempty"`
	PublishedAt       time.Time      `json:"publishedAt"`
	AgeMonths         int            `json:"ageMonths"`
	Metrics           ListingMetrics `json:"metrics"`
	MRRHistory        []MRRPoint     `json:"mrrHistory"`
	// EarlyAccessUntil is set while only members (and the seller) can see the listing.
	EarlyAccessUntil *time.Time `json:"earlyAccessUntil"`
	// ProViewer is true when the visitor is a Pro buyer, who gets the full
	// metrics history and can export it.
	ProViewer   bool         `json:"proViewer"`
	SaaSMetrics []SaaSMetric `json:"saasMetrics"`
	// MRRCaveats are part of the financials NDA section, so empty while it is hidden.
	MRRCaveats []MRRCaveat      `json:"mrrCaveats"`
	Traction   []TractionSignal `json:"traction"`
	// Traffic is verified site traffic (Plausible); part of the traction NDA section.
	Traffic          *VerifiedTraffic `json:"traffic"`
	Verifications    []Verification   `json:"verifications"`
	Inclusions       []string         `json:"inclusions"`
	Tech             ListingTech      `json:"tech"`
	Seller           PublicSeller     `json:"seller"`
	SupportDays      *int             `json:"supportDays"`
	NonCompeteMonths *int             `json:"nonCompeteMonths"`
	InspectionDays   int              `json:"inspectionDays"`
	Viewer           *ListingViewer   `json:"viewer"`
	// NDA is null when the listing needs no NDA.
	NDA *ListingNDA `json:"nda"`
	// BuyerRequirements is what a buyer must have before signing, offering, or bidding.
	BuyerRequirements ListingBuyerRequirements `json:"buyerRequirements"`
	// UnderLOI is true while a signed letter of intent still has exclusivity left.
	UnderLOI bool `json:"underLoi"`

	// Internal, for the auction panel.
	ReservePriceCents *int64      `json:"-"`
	HighBidderID      *uuid.UUID  `json:"-"`
	NDASettings       NDASettings `json:"-"`
}
