package models

import (
	"time"

	"github.com/google/uuid"
)

// Buyer types a person can choose on their buyer profile.
const (
	BuyerIndividual = "individual"
	BuyerCompany    = "company"
	BuyerFund       = "fund"
	BuyerSearchFund = "search_fund"
)

// BuyerTypes lists every buyer type, in the order shown on the form.
var BuyerTypes = []string{BuyerIndividual, BuyerCompany, BuyerFund, BuyerSearchFund}

// Proof-of-funds methods. Plaid is stored so a later change can record a tier
// from a one-time balance read; this build only accepts documents.
const (
	ProofMethodDocument = "document"
	ProofMethodPlaid    = "plaid"
)

// Proof-of-funds statuses.
const (
	ProofNone     = "none"
	ProofPending  = "pending"
	ProofVerified = "verified"
	ProofRejected = "rejected"
	ProofExpired  = "expired"
)

// Proof tiers are what a seller sees. The statement's amount is never stored
// as a number and never returned. Bounds are US dollars.
const (
	TierUnder50k = "under_50k" // up to, but not including, $50,000
	Tier50k250k  = "50k_250k"  // up to $250,000
	Tier250k1m   = "250k_1m"   // up to $1,000,000
	Tier1mPlus   = "1m_plus"   // above $1,000,000
)

// ProofTiers lists every tier, lowest first.
var ProofTiers = []string{TierUnder50k, Tier50k250k, Tier250k1m, Tier1mPlus}

// Tier ceilings in cents. under_50k stops one cent below $50,000.
const (
	tier50kCents  int64 = 5_000_000
	tier250kCents int64 = 25_000_000
	tier1mCents   int64 = 100_000_000
)

// MaxProofDocumentBytes caps a bank or brokerage statement.
const MaxProofDocumentBytes = 10 << 20

// ProofVerifiedFor is how long a verified tier stays current.
const ProofVerifiedFor = 90 * 24 * time.Hour

// ProofNoticeBefore is how far ahead the expiry email goes out.
const ProofNoticeBefore = 7 * 24 * time.Hour

// ProofDocumentKeepFor is how long the statement stays after review.
const ProofDocumentKeepFor = 30 * 24 * time.Hour

// TierForPrice is the lowest tier whose ceiling covers priceCents.
func TierForPrice(priceCents int64) string {
	switch {
	case priceCents < tier50kCents:
		return TierUnder50k
	case priceCents <= tier250kCents:
		return Tier50k250k
	case priceCents <= tier1mCents:
		return Tier250k1m
	default:
		return Tier1mPlus
	}
}

// TierCovers reports whether a buyer's tier can pay priceCents.
// A higher tier covers every lower price.
func TierCovers(tier string, priceCents int64) bool {
	ceil, ok := tierCeiling(tier)
	return ok && priceCents <= ceil
}

func tierCeiling(tier string) (int64, bool) {
	switch tier {
	case TierUnder50k:
		return tier50kCents - 1, true
	case Tier50k250k:
		return tier250kCents, true
	case Tier250k1m:
		return tier1mCents, true
	case Tier1mPlus:
		return 1<<63 - 1, true
	default:
		return 0, false
	}
}

// TierLabel is the tier as a seller reads it.
func TierLabel(tier string) string {
	switch tier {
	case TierUnder50k:
		return "Under $50k"
	case Tier50k250k:
		return "$50k–$250k"
	case Tier250k1m:
		return "$250k–$1m"
	case Tier1mPlus:
		return "$1m+"
	default:
		return ""
	}
}

// BuyerTypeLabel is the buyer type as a seller reads it.
func BuyerTypeLabel(t string) string {
	switch t {
	case BuyerIndividual:
		return "Individual"
	case BuyerCompany:
		return "Company"
	case BuyerFund:
		return "Fund"
	case BuyerSearchFund:
		return "Search fund"
	default:
		return ""
	}
}

// BuyerProfile is the owner's editable buyer profile, plus the private proof state.
type BuyerProfile struct {
	Saved             bool       `json:"saved"`
	BuyerType         string     `json:"buyerType"`
	CompanyName       string     `json:"companyName"`
	About             string     `json:"about"`
	BudgetMinCents    *int64     `json:"budgetMinCents"`
	BudgetMaxCents    *int64     `json:"budgetMaxCents"`
	Currency          string     `json:"currency"`
	Categories        []string   `json:"categories"`
	BusinessModels    []string   `json:"businessModels"`
	MinMRRCents       *int64     `json:"minMrrCents"`
	MaxMRRCents       *int64     `json:"maxMrrCents"`
	AcquisitionsCount *int       `json:"acquisitionsCount"`
	LinkedInURL       string     `json:"linkedinUrl"`
	WebsiteURL        string     `json:"websiteUrl"`
	UpdatedAt         *time.Time `json:"updatedAt"`
	// OpenToInvitations lets sellers whose listing matches invite this buyer.
	OpenToInvitations bool `json:"openToInvitations"`
	// Completeness is 0–100, counted from the fields a seller uses to judge a buyer.
	Completeness int        `json:"completeness"`
	OfferCount   int        `json:"offerCount"`
	Proof        ProofState `json:"proof"`
}

// Finish fills derived fields after a scan.
func (p *BuyerProfile) Finish() {
	if p.Categories == nil {
		p.Categories = []string{}
	}
	if p.BusinessModels == nil {
		p.BusinessModels = []string{}
	}
	if p.Currency == "" {
		p.Currency = "USD"
	}
	p.Completeness = p.completeness()
}

func (p BuyerProfile) completeness() int {
	n := 0
	if Valid(p.BuyerType, BuyerTypes) {
		n++
	}
	if p.About != "" {
		n++
	}
	if p.BudgetMinCents != nil && p.BudgetMaxCents != nil {
		n++
	}
	if len(p.Categories) > 0 {
		n++
	}
	if len(p.BusinessModels) > 0 {
		n++
	}
	if p.MinMRRCents != nil || p.MaxMRRCents != nil {
		n++
	}
	if p.AcquisitionsCount != nil {
		n++
	}
	if p.LinkedInURL != "" {
		n++
	}
	if p.WebsiteURL != "" {
		n++
	}
	// An individual has no company name to give, so that point is theirs.
	if p.BuyerType == BuyerIndividual || p.CompanyName != "" {
		n++
	}
	return n * 10
}

// PublicBuyer is the buyer section of a public profile. Nil when they have no profile.
type PublicBuyer struct {
	BuyerType         string   `json:"buyerType"`
	CompanyName       string   `json:"companyName"`
	About             string   `json:"about"`
	BudgetMinCents    *int64   `json:"budgetMinCents"`
	BudgetMaxCents    *int64   `json:"budgetMaxCents"`
	Currency          string   `json:"currency"`
	Categories        []string `json:"categories"`
	BusinessModels    []string `json:"businessModels"`
	MinMRRCents       *int64   `json:"minMrrCents"`
	MaxMRRCents       *int64   `json:"maxMrrCents"`
	AcquisitionsCount *int     `json:"acquisitionsCount"`
	LinkedInURL       string   `json:"linkedinUrl"`
	WebsiteURL        string   `json:"websiteUrl"`
	ProofOfFunds      bool     `json:"proofOfFunds"`
	ProofTier         string   `json:"proofTier"`
}

// Finish fills empty slices so the JSON is always an array.
func (p *PublicBuyer) Finish() {
	if p.Categories == nil {
		p.Categories = []string{}
	}
	if p.BusinessModels == nil {
		p.BusinessModels = []string{}
	}
}

// ProofState is the buyer's own proof of funds. RejectionReason is private.
type ProofState struct {
	Status          string     `json:"status"`
	Tier            string     `json:"tier"`
	RejectionReason string     `json:"rejectionReason"`
	ExpiresAt       *time.Time `json:"expiresAt"`
	Pending         bool       `json:"pending"`
}

// BuyerSummary is what a seller sees when deciding on a buyer. It never includes an email.
type BuyerSummary struct {
	ID               uuid.UUID `json:"id"`
	DisplayName      string    `json:"displayName"`
	AvatarURL        string    `json:"avatarUrl"`
	BuyerType        string    `json:"buyerType"`
	BudgetMinCents   *int64    `json:"budgetMinCents"`
	BudgetMaxCents   *int64    `json:"budgetMaxCents"`
	Currency         string    `json:"currency"`
	IdentityVerified bool      `json:"identityVerified"`
	BackgroundClear  bool      `json:"backgroundClear"`
	ProofOfFunds     bool      `json:"proofOfFunds"`
	ProofTier        string    `json:"proofTier"`
	MemberSince      time.Time `json:"memberSince"`
	// ProBuyer is true for a current buyer_pro member.
	ProBuyer bool `json:"proBuyer"`
	// Acquisitions is completed deals on Product Exit where this person was the buyer.
	Acquisitions int `json:"acquisitions"`
	// ResponseRateBps is how often they replied after the other person wrote, in basis points.
	// Null when nobody has written to them yet.
	ResponseRateBps *int `json:"responseRateBps"`
	// RatingAverage is null until the buyer has a visible review.
	RatingAverage *float64 `json:"ratingAverage"`
	RatingCount   int      `json:"ratingCount"`
}

// ListingBuyerRequirements is what a listing asks of a buyer before they can engage.
type ListingBuyerRequirements struct {
	RequireIdentity     bool `json:"requireIdentity"`
	RequireProofOfFunds bool `json:"requireProofOfFunds"`
	// ProofTier is the lowest tier that covers the asking price, when proof is required.
	ProofTier string `json:"proofTier"`
}

// AdminProof is one statement in the review queue. The file itself is a separate request.
type AdminProof struct {
	ID              uuid.UUID  `json:"id"`
	UserID          uuid.UUID  `json:"userId"`
	DisplayName     string     `json:"displayName"`
	Email           string     `json:"email"`
	Method          string     `json:"method"`
	Status          string     `json:"status"`
	Tier            string     `json:"tier"`
	RejectionReason string     `json:"rejectionReason"`
	Filename        string     `json:"filename"`
	HasDocument     bool       `json:"hasDocument"`
	CreatedAt       time.Time  `json:"createdAt"`
	ReviewedAt      *time.Time `json:"reviewedAt"`
	ExpiresAt       *time.Time `json:"expiresAt"`
}

// Requirement codes returned with BUYER_REQUIREMENTS_NOT_MET.
const (
	MissingIdentity     = "identity"
	MissingProofOfFunds = "proof_of_funds"
)
