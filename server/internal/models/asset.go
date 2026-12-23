package models

import (
	"time"

	"github.com/google/uuid"
)

// What a listing sells. It is separate from the industry category.
const (
	AssetWebApp           = "web_app"
	AssetMobileApp        = "mobile_app"
	AssetBrowserExtension = "browser_extension"
	AssetAPI              = "api"
	AssetCompany          = "company"
	AssetSocialChannel    = "social_channel"
	AssetOther            = "other"
)

// AssetTypes lists every asset type, in the order shown to people.
var AssetTypes = []string{AssetWebApp, AssetMobileApp, AssetBrowserExtension, AssetAPI, AssetCompany, AssetSocialChannel, AssetOther}

// NoDomainKindFor is the "no domain to verify" kind a new product of this type
// starts with when the seller gives no website, or nil when it needs a domain
// (or, for a channel, has no domain step at all).
func NoDomainKindFor(assetType string) *string {
	kind := ""
	switch assetType {
	case AssetMobileApp:
		kind = NoDomainMobileApp
	case AssetBrowserExtension:
		kind = NoDomainBrowserExtension
	case AssetAPI:
		kind = NoDomainAPIOnly
	case AssetOther:
		kind = NoDomainOther
	default:
		return nil
	}
	return &kind
}

// ChannelYouTube is the only platform channels can be on so far.
const ChannelYouTube = "youtube"

// Channel revenue review statuses.
const (
	ChannelReviewPending    = "pending"
	ChannelReviewApproved   = "approved"
	ChannelReviewDeclined   = "declined"
	ChannelReviewWithdrawn  = "withdrawn"
	ChannelReviewSuperseded = "superseded"
)

// ChannelDetails are a social channel's facts, as its seller states them.
// Money is a monthly average in the listing's currency.
type ChannelDetails struct {
	Platform            string `json:"platform"`
	ChannelURL          string `json:"channelUrl"`
	Niche               string `json:"niche"`
	Subscribers         int64  `json:"subscribers"`
	MonthlyViews        int64  `json:"monthlyViews"`
	Monetized           bool   `json:"monetized"`
	BrandAccount        bool   `json:"brandAccount"`
	ActiveStrikes       int    `json:"activeStrikes"`
	ContentNotes        string `json:"contentNotes"`
	MonthlyRevenueCents int64  `json:"monthlyRevenueCents"`
	MonthlyProfitCents  *int64 `json:"monthlyProfitCents"`
}

// ListingChannel is a channel as buyers see it. A nil field is hidden by the
// NDA or was not stated.
type ListingChannel struct {
	Platform            string  `json:"platform"`
	ChannelURL          *string `json:"channelUrl"`   // identity
	Niche               string  `json:"niche"`        // always shown
	Subscribers         *int64  `json:"subscribers"`  // traction
	MonthlyViews        *int64  `json:"monthlyViews"` // traction
	Monetized           bool    `json:"monetized"`
	BrandAccount        bool    `json:"brandAccount"`
	ActiveStrikes       int     `json:"activeStrikes"`
	ContentNotes        *string `json:"contentNotes"`        // description
	MonthlyRevenueCents *int64  `json:"monthlyRevenueCents"` // financials
	MonthlyProfitCents  *int64  `json:"monthlyProfitCents"`  // financials
	// RevenueReviewedAt is when staff approved the seller's revenue exports. A
	// person's check on that date, never "verified revenue".
	RevenueReviewedAt *time.Time `json:"revenueReviewedAt"` // financials
}

// ChannelReview is the seller's view of their latest revenue review.
type ChannelReview struct {
	ID                  uuid.UUID           `json:"id"`
	Status              string              `json:"status"`
	MonthlyRevenueCents int64               `json:"monthlyRevenueCents"`
	PeriodFrom          string              `json:"periodFrom"` // YYYY-MM-DD
	PeriodTo            string              `json:"periodTo"`
	SubmittedAt         time.Time           `json:"submittedAt"`
	DecidedAt           *time.Time          `json:"decidedAt"`
	Reason              string              `json:"reason"`
	Files               []ChannelReviewFile `json:"files"`
}

// ChannelReviewFile is one uploaded export, without its bytes.
type ChannelReviewFile struct {
	ID          uuid.UUID `json:"id"`
	FileName    string    `json:"fileName"`
	ContentType string    `json:"contentType"`
	SizeBytes   int       `json:"sizeBytes"`
}

// AdminChannelReview is a revenue review in the staff queue.
type AdminChannelReview struct {
	ChannelReview
	ProductID   uuid.UUID `json:"productId"`
	ProductName string    `json:"productName"`
	ChannelURL  string    `json:"channelUrl"`
	Currency    string    `json:"currency"`
	SellerID    uuid.UUID `json:"sellerId"`
	SellerName  string    `json:"sellerName"`
	SellerEmail string    `json:"sellerEmail"`
	// OtherProducts counts other products that claim the same channel.
	OtherProducts int `json:"otherProducts"`
}
