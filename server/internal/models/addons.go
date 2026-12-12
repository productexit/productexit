package models

import "time"

// ValuationReport is a frozen snapshot: it never changes after it is made.
type ValuationReport struct {
	ID        string                 `json:"id"`
	ProductID string                 `json:"productId"`
	CreatedAt time.Time              `json:"createdAt"`
	Payload   ValuationReportPayload `json:"payload"`
}

// ValuationReportPayload is what the report page renders.
type ValuationReportPayload struct {
	ModelVersion    string               `json:"modelVersion"`
	RevenueVerified bool                 `json:"revenueVerified"`
	LowCents        int64                `json:"lowCents"`
	MidCents        int64                `json:"midCents"`
	HighCents       int64                `json:"highCents"`
	MultipleRevenue float64              `json:"multipleRevenue"`
	Factors         []ValuationFactor    `json:"factors"`
	Sensitivity     ValuationSensitivity `json:"sensitivity"`
	Comparables     []ComparableSale     `json:"comparables"`
	Recommendations []string             `json:"recommendations"`
	Disclaimer      string               `json:"disclaimer"`
}

// ValuationSensitivity is the mid value at each growth and churn pair.
type ValuationSensitivity struct {
	GrowthBps []int     `json:"growthBps"`
	ChurnBps  []int     `json:"churnBps"`
	MidCents  [][]int64 `json:"midCents"` // [growth][churn]
}

// ComparableSale is a completed sale in the same category. It carries no names.
type ComparableSale struct {
	Category    string    `json:"category"`
	Stage       string    `json:"stage"`
	PriceCents  int64     `json:"priceCents"`
	Currency    string    `json:"currency"`
	CompletedOn time.Time `json:"completedOn"`
}

// DDReview is an assisted due-diligence request for one deal.
type DDReview struct {
	ID                string     `json:"id"`
	DealID            string     `json:"dealId"`
	Status            string     `json:"status"`
	SellerConsentedAt *time.Time `json:"sellerConsentedAt"`
	AssigneeName      string     `json:"assigneeName"`
	DeliveredAt       *time.Time `json:"deliveredAt"`
	HasDeliverable    bool       `json:"hasDeliverable"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// ManagedLead is a managed-sale enquiry from a seller.
type ManagedLead struct {
	ID               string    `json:"id"`
	ListingID        string    `json:"listingId"`
	ProductName      string    `json:"productName"`
	SellerName       string    `json:"sellerName"`
	SellerEmail      string    `json:"sellerEmail"`
	AskingPriceCents int64     `json:"askingPriceCents"`
	Currency         string    `json:"currency"` // the listing's; empty once the listing is gone
	Message          string    `json:"message"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
}
