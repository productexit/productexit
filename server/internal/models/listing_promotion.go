package models

import "time"

// How an admin's promotion of a listing ends.
const (
	PromotionDays         = "days"
	PromotionDate         = "date"
	PromotionUntilSold    = "until_sold"
	PromotionUntilRemoved = "until_removed"
)

// ListingPromotion is an admin's free featured placement of one listing; the
// listing's success fee is waived while it is active.
type ListingPromotion struct {
	EndRule       string     `json:"endRule"`
	EndsAt        *time.Time `json:"endsAt"`
	Note          string     `json:"note"`
	CreatedByName string     `json:"createdByName"`
	CreatedAt     time.Time  `json:"createdAt"`
	EndedAt       *time.Time `json:"endedAt"`
	EndReason     string     `json:"endReason"` // "" | admin | sold | removed | relisted
	Active        bool       `json:"active"`
}
