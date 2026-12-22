package models

import (
	"time"

	"github.com/google/uuid"
)

// BlockedPerson is someone the caller has blocked.
type BlockedPerson struct {
	UserID      uuid.UUID `json:"userId"`
	DisplayName string    `json:"displayName"`
	AvatarURL   string    `json:"avatarUrl"`
	CreatedAt   time.Time `json:"createdAt"`
}
