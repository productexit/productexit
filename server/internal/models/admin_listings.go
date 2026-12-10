package models

import (
	"time"

	"github.com/google/uuid"
)

// Listing moderation statuses (see ListingDraft and friends in listing.go).
const (
	ListingPendingReview = "pending_review"
	ListingRemoved       = "removed"
)

// ListingHidden reports whether a listing in this status is invisible to
// everyone but its seller and staff.
func ListingHidden(status string) bool {
	switch status {
	case ListingDraft, ListingPendingReview, ListingRemoved:
		return true
	}
	return false
}

// Listing review modes (platform_settings.listing_review_mode).
const (
	ReviewOff          = "off"
	ReviewFirstListing = "first_listing"
	ReviewAll          = "all"
)

// Flag reasons a user may report a listing for.
var UserFlagReasons = []string{"misleading", "scam", "prohibited", "ip", "other"}

// AdminListingRow is a listing in the staff table. Names are unmasked.
type AdminListingRow struct {
	ID               uuid.UUID  `json:"id"`
	ProductID        uuid.UUID  `json:"productId"`
	Name             string     `json:"name"`
	SellerID         uuid.UUID  `json:"sellerId"`
	SellerName       string     `json:"sellerName"`
	Status           string     `json:"status"`
	ListingType      string     `json:"listingType"`
	AskingPriceCents int64      `json:"askingPriceCents"`
	Currency         string     `json:"currency"`
	PublishedAt      *time.Time `json:"publishedAt"`
	SubmittedAt      *time.Time `json:"submittedAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	OfferCount       int        `json:"offerCount"`
	OpenFlags        int        `json:"openFlags"`
	Verifications    []string   `json:"verifications"`
}

// AdminListingPage is one page of the staff table.
type AdminListingPage struct {
	Listings   []AdminListingRow `json:"listings"`
	NextCursor string            `json:"nextCursor"`
}

// ListingFlag is a report or automated signal on a listing.
type ListingFlag struct {
	ID             uuid.UUID  `json:"id"`
	ListingID      uuid.UUID  `json:"listingId"`
	Source         string     `json:"source"`
	Reason         string     `json:"reason"`
	Detail         string     `json:"detail"`
	Status         string     `json:"status"`
	ReporterName   string     `json:"reporterName"`
	CreatedAt      time.Time  `json:"createdAt"`
	ResolvedAt     *time.Time `json:"resolvedAt"`
	ResolutionNote string     `json:"resolutionNote"`
}

// AdminListingOffer is an offer as staff see it.
type AdminListingOffer struct {
	ID          uuid.UUID `json:"id"`
	BuyerName   string    `json:"buyerName"`
	AmountCents int64     `json:"amountCents"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

// AdminListingDeal is a deal on the listing.
type AdminListingDeal struct {
	ID          uuid.UUID `json:"id"`
	Reference   string    `json:"reference"`
	Status      string    `json:"status"`
	AmountCents int64     `json:"amountCents"`
	BuyerName   string    `json:"buyerName"`
	CreatedAt   time.Time `json:"createdAt"`
}

// AdminListingSignature is an NDA signature on the listing.
type AdminListingSignature struct {
	ID         uuid.UUID `json:"id"`
	SignerName string    `json:"signerName"`
	Status     string    `json:"status"`
	SignedAt   time.Time `json:"signedAt"`
}

// AuditEntry is one line of the audit trail.
type AuditEntry struct {
	Action    string         `json:"action"`
	ActorName string         `json:"actorName"`
	Data      map[string]any `json:"data"`
	CreatedAt time.Time      `json:"createdAt"`
}

// AdminListingDetail is everything staff see about one listing.
type AdminListingDetail struct {
	AdminListingRow
	Tagline         string                  `json:"tagline"`
	Description     string                  `json:"description"`
	Category        string                  `json:"category"`
	WebsiteURL      string                  `json:"websiteUrl"`
	SaleReason      string                  `json:"saleReason"`
	MRRCents        *int64                  `json:"mrrCents"`
	RemovedAt       *time.Time              `json:"removedAt"`
	RemovalReason   string                  `json:"removalReason"`
	ReviewNote      string                  `json:"reviewNote"`
	Flags           []ListingFlag           `json:"flags"`
	Offers          []AdminListingOffer     `json:"offers"`
	Deals           []AdminListingDeal      `json:"deals"`
	Signatures      []AdminListingSignature `json:"signatures"`
	History         []AuditEntry            `json:"history"`
	CanAct          bool                    `json:"canAct"`
	SellerCreatedAt time.Time               `json:"sellerCreatedAt"`
	// PublicAt is when the listing opens to everyone; a future time means it is
	// still in early access.
	PublicAt  *time.Time        `json:"publicAt"`
	Promotion *ListingPromotion `json:"promotion"`
}
