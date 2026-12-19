package models

import (
	"time"

	"github.com/google/uuid"
)

// MaxReviewBody and MaxReviewReply bound the text of a review and its reply.
const (
	MaxReviewBody   = 2000
	MaxReviewReply  = 1000
	MaxReportReason = 1000
)

// Review report actions staff can take.
const (
	ReviewReportDismiss = "dismiss"
	ReviewReportHide    = "hide"
)

// ReviewReply is the reviewee's one public answer.
type ReviewReply struct {
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Review is one party's review of the other after a completed deal.
type Review struct {
	ID                uuid.UUID `json:"id"`
	DealID            uuid.UUID `json:"dealId"`
	ReviewerID        uuid.UUID `json:"reviewerId"`
	ReviewerName      string    `json:"reviewerName"`
	ReviewerAvatarURL string    `json:"reviewerAvatarUrl"`
	// ReviewerRole is the side the reviewer was on: buyer or seller.
	ReviewerRole string    `json:"reviewerRole"`
	RevieweeID   uuid.UUID `json:"revieweeId"`
	Rating       int       `json:"rating"`
	// Accuracy and Handover are set only on reviews of a seller.
	Accuracy      *int         `json:"accuracy"`
	Communication int          `json:"communication"`
	Handover      *int         `json:"handover"`
	Body          string       `json:"body"`
	CreatedAt     time.Time    `json:"createdAt"`
	PublishedAt   *time.Time   `json:"publishedAt"`
	Reply         *ReviewReply `json:"reply"`
	// Hidden is true when staff removed the review from the public profile.
	Hidden bool `json:"hidden"`
	// ListingName is the listing as the public may see it: "a SaaS business
	// in {category}" while its NDA hides the identity.
	ListingName string `json:"listingName"`
}

// DealReviewState is what the deal room needs to offer and show reviews.
type DealReviewState struct {
	// CanReview is true while the deal is completed, the window is open and the viewer hasn't reviewed.
	CanReview bool `json:"canReview"`
	// WindowEndsAt is when reviews close, null until the deal completes.
	WindowEndsAt *time.Time `json:"windowEndsAt"`
	RevieweeID   uuid.UUID  `json:"revieweeId"`
	RevieweeName string     `json:"revieweeName"`
	// RevieweeRole is buyer or seller. The seller is also rated on accuracy and handover.
	RevieweeRole string `json:"revieweeRole"`
	// Mine is the viewer's own review. Theirs is the other party's, and stays null until both are published.
	Mine   *Review `json:"mine"`
	Theirs *Review `json:"theirs"`
	// PublishesAt is the latest time Mine goes public if the other side doesn't review first.
	PublishesAt *time.Time `json:"publishesAt"`
}

// TrackRecord is the verified history on a public profile.
type TrackRecord struct {
	DealsAsBuyer  int `json:"dealsAsBuyer"`
	DealsAsSeller int `json:"dealsAsSeller"`
	// VolumeBand is a coarse range for the total of completed deals, empty with none.
	VolumeBand string `json:"volumeBand"`
	// RatingAverage is null until there is a visible review.
	RatingAverage        *float64 `json:"ratingAverage"`
	RatingCount          int      `json:"ratingCount"`
	AccuracyAverage      *float64 `json:"accuracyAverage"`
	CommunicationAverage *float64 `json:"communicationAverage"`
	HandoverAverage      *float64 `json:"handoverAverage"`
	// MedianResponseSeconds is the median time to a first reply to an inquiry
	// over the last 90 days. Null with no answered inquiries.
	MedianResponseSeconds *int      `json:"medianResponseSeconds"`
	RecentDeals           []DealRef `json:"recentDeals"`
}

// DealRef is a completed deal on a profile. The name follows the NDA mask.
type DealRef struct {
	ListingName string    `json:"listingName"`
	Role        string    `json:"role"`
	CompletedAt time.Time `json:"completedAt"`
}

// VolumeBand names the range a total of completed deals (in US cents) falls in.
func VolumeBand(totalCents int64) string {
	const k = int64(100_000)
	switch {
	case totalCents <= 0:
		return ""
	case totalCents < 10*k:
		return "Under $10k"
	case totalCents < 50*k:
		return "$10k–$50k"
	case totalCents < 100*k:
		return "$50k–$100k"
	case totalCents < 500*k:
		return "$100k–$500k"
	case totalCents < 1000*k:
		return "$500k–$1M"
	default:
		return "$1M+"
	}
}

// HiddenListingName is how a profile refers to a listing whose NDA hides its identity.
func HiddenListingName(category string) string {
	return "a SaaS business in " + CategoryLabel(category)
}

// ReportedReview is a review in the staff reports queue.
type ReportedReview struct {
	Review
	RevieweeName string              `json:"revieweeName"`
	HiddenReason string              `json:"hiddenReason"`
	Reports      []ReviewReportEntry `json:"reports"`
	Status       string              `json:"status"`
}

// ReviewReportEntry is one reviewee's report.
type ReviewReportEntry struct {
	ReporterName string    `json:"reporterName"`
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"createdAt"`
}
