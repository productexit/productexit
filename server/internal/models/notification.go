package models

import (
	"time"

	"github.com/google/uuid"
)

// Notification is one entry in a user's in-app notification centre.
type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      string     `json:"link"`
	ReadAt    *time.Time `json:"readAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

// NotificationPage is one page of notifications, newest first.
type NotificationPage struct {
	Notifications []Notification `json:"notifications"`
	// NextCursor is empty on the last page.
	NextCursor string `json:"nextCursor"`
}

// EmailDelivery is one row of the outbox as an admin sees it. The recipient's
// address is shown only to admins.
type EmailDelivery struct {
	ID          uuid.UUID  `json:"id"`
	TemplateKey string     `json:"templateKey"`
	Recipient   string     `json:"recipient"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	LastError   string     `json:"lastError"`
	SendAfter   time.Time  `json:"sendAfter"`
	SentAt      *time.Time `json:"sentAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// EmailDeliveryList is the recent outbox.
type EmailDeliveryList struct {
	Deliveries []EmailDelivery `json:"deliveries"`
}
