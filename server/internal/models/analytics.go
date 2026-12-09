package models

import "github.com/google/uuid"

// Source classes for a listing view.
const (
	ViewSourceSearch     = "search"
	ViewSourceDirect     = "direct"
	ViewSourceSocial     = "social"
	ViewSourceEmailAlert = "email_alert"
	ViewSourceInternal   = "internal"
	ViewSourceOther      = "other"
	// ViewSourceAIAgent is an AI assistant fetching the listing for a person or
	// a search answer. It counts as a view but never as a unique visitor.
	ViewSourceAIAgent = "ai_agent"
	// ViewSourcePaid is a visit from a boost's ad (?src=boost or ?src=paid).
	// These are people, so they count as unique visitors.
	ViewSourcePaid = "paid"
)

// AnalyticsDay is one day of the views chart. Views include AgentViews (AI
// agents); unique visitors are people only, counted per day: the visitor hash
// rotates daily, so nobody is followed across days.
type AnalyticsDay struct {
	Day            string `json:"day"`
	Views          int    `json:"views"`
	AgentViews     int    `json:"agentViews"`
	UniqueVisitors int    `json:"uniqueVisitors"`
}

// AnalyticsSource is the views that came from one class of referrer.
type AnalyticsSource struct {
	Source string  `json:"source"`
	Views  int     `json:"views"`
	Share  float64 `json:"share"`
}

// AnalyticsFunnel counts what happened on a listing in the chosen range.
// Watchers is the current total, WatchersNew the part added in the range.
// Views include AgentViews; UniqueVisitors and the steps are people only.
type AnalyticsFunnel struct {
	Views            int `json:"views"`
	AgentViews       int `json:"agentViews"`
	UniqueVisitors   int `json:"uniqueVisitors"`
	Watchers         int `json:"watchers"`
	WatchersNew      int `json:"watchersNew"`
	NDARequests      int `json:"ndaRequests"`
	NDAApproved      int `json:"ndaApproved"`
	NDADeclined      int `json:"ndaDeclined"`
	Conversations    int `json:"conversations"`
	DataRoomVisitors int `json:"dataRoomVisitors"`
	Offers           int `json:"offers"`
	Bids             int `json:"bids"`
	// Buyers is the people who made an offer or a bid.
	Buyers            int    `json:"buyers"`
	Currency          string `json:"currency"`
	HighestOfferCents *int64 `json:"highestOfferCents"`
	MedianOfferCents  *int64 `json:"medianOfferCents"`
	HighestBidCents   *int64 `json:"highestBidCents"`
}

// FunnelStep is one row of the conversion table. Rates are fractions (0.05 = 5%),
// null when the denominator is zero.
type FunnelStep struct {
	Key            string   `json:"key"`
	Label          string   `json:"label"`
	Count          int      `json:"count"`
	RateOfVisitors *float64 `json:"rateOfVisitors"`
}

// AnalyticsBenchmark compares a listing with the median of live listings in
// the same category and price band. It is only returned for 10 or more.
type AnalyticsBenchmark struct {
	Category             string  `json:"category"`
	PriceBand            string  `json:"priceBand"`
	Comparable           int     `json:"comparable"`
	ViewsPerDay          float64 `json:"viewsPerDay"`
	MedianViewsPerDay    float64 `json:"medianViewsPerDay"`
	EngagementRate       float64 `json:"engagementRate"`
	MedianEngagementRate float64 `json:"medianEngagementRate"`
}

// AnalyticsTip is one rule-based suggestion. Href is the page that fixes it.
type AnalyticsTip struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

// ListingAnalytics is GET /studio/products/{id}/analytics.
type ListingAnalytics struct {
	ListingID     *uuid.UUID          `json:"listingId"`
	ListingStatus *string             `json:"listingStatus"`
	Range         int                 `json:"range"`
	Series        []AnalyticsDay      `json:"series"`
	Sources       []AnalyticsSource   `json:"sources"`
	Funnel        AnalyticsFunnel     `json:"funnel"`
	Steps         []FunnelStep        `json:"steps"`
	Benchmark     *AnalyticsBenchmark `json:"benchmark"`
	Tips          []AnalyticsTip      `json:"tips"`
}

// ListingTraffic is the last-7-days numbers shown on each Studio row.
type ListingTraffic struct {
	Views7d       int `json:"views7d"`
	Watchers      int `json:"watchers"`
	NewWatchers7d int `json:"newWatchers7d"`
}
