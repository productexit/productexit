package models

import (
	"time"

	"github.com/google/uuid"
)

// Dispute outcomes staff can record.
const (
	OutcomeResume        = "resume"
	OutcomeCancel        = "cancel"
	OutcomeReferToEscrow = "refer_to_escrow"
)

// Note visibility.
const (
	NoteInternal = "internal"
	NoteParties  = "parties"
)

// Message report actions.
const (
	ReportDismiss       = "dismiss"
	ReportRemoveMessage = "remove_message"
	ReportSuspendSender = "suspend_sender"
)

// AdminDisputeRow is a dispute in the staff queue.
type AdminDisputeRow struct {
	ID                  uuid.UUID  `json:"id"`
	DealID              uuid.UUID  `json:"dealId"`
	DealReference       string     `json:"dealReference"`
	ListingID           uuid.UUID  `json:"listingId"`
	ListingName         string     `json:"listingName"`
	Buyer               Party      `json:"buyer"`
	Seller              Party      `json:"seller"`
	AmountCents         int64      `json:"amountCents"`
	Currency            string     `json:"currency"`
	DealStatus          string     `json:"dealStatus"`
	StatusBeforeDispute *string    `json:"statusBeforeDispute"`
	Reason              string     `json:"reason"`
	OpenedByName        string     `json:"openedByName"`
	Status              string     `json:"status"`
	Outcome             *string    `json:"outcome"`
	ResolutionNote      string     `json:"resolutionNote"`
	CreatedAt           time.Time  `json:"createdAt"`
	ResolvedAt          *time.Time `json:"resolvedAt"`
	EscrowStatus        *string    `json:"escrowStatus"`
}

// AdminDisputePage is one page of the dispute queue.
type AdminDisputePage struct {
	Disputes   []AdminDisputeRow `json:"disputes"`
	NextCursor string            `json:"nextCursor"`
}

// DisputeNote is a staff note on a dispute.
type DisputeNote struct {
	ID         int64     `json:"id"`
	AuthorName string    `json:"authorName"`
	Body       string    `json:"body"`
	Visibility string    `json:"visibility"`
	CreatedAt  time.Time `json:"createdAt"`
}

// PartyCheck is what staff see about one side of a deal.
type PartyCheck struct {
	ID                    uuid.UUID `json:"id"`
	DisplayName           string    `json:"displayName"`
	KYCStatus             string    `json:"kycStatus"`
	BackgroundCheckStatus string    `json:"backgroundCheckStatus"`
}

// AdminDisputeDetail is a dispute with the whole deal room, read-only.
type AdminDisputeDetail struct {
	AdminDisputeRow
	Deal        Deal          `json:"deal"`
	Notes       []DisputeNote `json:"notes"`
	BuyerCheck  PartyCheck    `json:"buyerCheck"`
	SellerCheck PartyCheck    `json:"sellerCheck"`
	CanResolve  bool          `json:"canResolve"`
	Funded      bool          `json:"funded"`
	// Documents are both parties' executed copies of what was signed on the deal.
	Documents []ExecutedDocument `json:"documents"`
}

// ReportedMessage is one reported message with the thread around it.
type ReportedMessage struct {
	MessageID       uuid.UUID        `json:"messageId"`
	ConversationID  uuid.UUID        `json:"conversationId"`
	ListingName     string           `json:"listingName"`
	Body            string           `json:"body"`
	Removed         bool             `json:"removed"`
	SentAt          time.Time        `json:"sentAt"`
	Sender          Party            `json:"sender"`
	SenderSuspended bool             `json:"senderSuspended"`
	Reports         []ReportEntry    `json:"reports"`
	Context         []ContextMessage `json:"context"`
	Status          string           `json:"status"`
}

// ReportEntry is one user's report of a message.
type ReportEntry struct {
	ReporterName string    `json:"reporterName"`
	Reason       string    `json:"reason"`
	Details      string    `json:"details"`
	CreatedAt    time.Time `json:"createdAt"`
}

// ContextMessage is a neighbouring message in the reported thread.
type ContextMessage struct {
	ID         uuid.UUID `json:"id"`
	SenderName string    `json:"senderName"`
	Body       string    `json:"body"`
	SentAt     time.Time `json:"sentAt"`
	Reported   bool      `json:"reported"`
}
