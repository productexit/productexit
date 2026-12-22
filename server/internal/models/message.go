package models

import (
	"time"

	"github.com/google/uuid"
)

// Report reasons a user can give for a message.
var ReportReasons = []string{"spam", "harassment", "scam", "inappropriate", "other"}

// ValidReportReason reports whether r is a reason the platform stores.
func ValidReportReason(r string) bool {
	for _, v := range ReportReasons {
		if v == r {
			return true
		}
	}
	return false
}

// Attachment is a file on a message. The bytes are served separately.
type Attachment struct {
	ID          uuid.UUID `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	SizeBytes   int       `json:"sizeBytes"`
	Previewable bool      `json:"previewable"`
}

// ChatMessage is one message in a conversation. Body is markdown.
type ChatMessage struct {
	ID           uuid.UUID `json:"id"`
	SenderID     uuid.UUID `json:"senderId"`
	Body         string    `json:"body"`
	CreatedAt    time.Time `json:"createdAt"`
	LikeCount    int       `json:"likeCount"`
	LikedByMe    bool      `json:"likedByMe"`
	ReportedByMe bool      `json:"reportedByMe"`
	// Removed is true once staff removed the message; Body is then a notice.
	Removed     bool         `json:"removed"`
	Attachments []Attachment `json:"attachments"`
}

// ConversationParty is the other side of a conversation. Never contact details.
type ConversationParty struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
	AvatarURL   string    `json:"avatarUrl"`
}

// ConversationSummary is a row in the inbox.
type ConversationSummary struct {
	ID            uuid.UUID         `json:"id"`
	ListingID     uuid.UUID         `json:"listingId"`
	ListingName   string            `json:"listingName"`
	Role          string            `json:"role"` // buyer | seller: the viewer's side
	Other         ConversationParty `json:"other"`
	LastMessage   string            `json:"lastMessage"` // markdown, truncated
	LastMessageAt time.Time         `json:"lastMessageAt"`
	UnreadCount   int               `json:"unreadCount"`
}

// Conversation is a full thread.
type Conversation struct {
	ConversationSummary
	Messages []ChatMessage `json:"messages"`
	// BlockedByMe is whether the viewer blocked the other person. Being blocked
	// by them is never shown.
	BlockedByMe bool `json:"blockedByMe"`
	// Buyer is the other person when the viewer is the seller. Null for the buyer.
	Buyer *BuyerSummary `json:"buyer"`
}

// PreviewableType reports whether a file of this type is safe to show inline.
// SVG and HTML are deliberately absent: they can run script.
func PreviewableType(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf":
		return true
	default:
		return false
	}
}
