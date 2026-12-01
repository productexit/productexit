package models

import (
	"time"

	"github.com/google/uuid"
)

// What an executed document was made from.
const (
	ExecutedDealAgreement = "deal_agreement" // includes the letter of intent (agreement kind "loi")
	ExecutedLOIAmendment  = "loi_amendment"
	ExecutedNDA           = "nda"
	ExecutedSellerNote    = "seller_note"
	ExecutedEarnout       = "earnout"
)

// Executed document statuses.
const (
	ExecutedPreparing = "preparing"
	ExecutedReady     = "ready"
)

// ExecutedDocument is one party's executed copy of a signed document. The file
// fields are empty while it is being prepared.
type ExecutedDocument struct {
	ID             uuid.UUID  `json:"id"`
	Kind           string     `json:"kind"`
	AgreementKind  string     `json:"agreementKind"`
	Title          string     `json:"title"`
	Reference      string     `json:"reference"` // the deal reference; empty for an NDA
	DealID         *uuid.UUID `json:"dealId"`
	NDASignatureID *uuid.UUID `json:"ndaSignatureId"`
	ListingID      uuid.UUID  `json:"listingId"`
	Role           string     `json:"role"` // whose copy: buyer or seller
	Status         string     `json:"status"`
	SignedAt       time.Time  `json:"signedAt"`
	GeneratedAt    *time.Time `json:"generatedAt"`
	AuditRecorded  bool       `json:"auditRecorded"`
	Filename       string     `json:"filename"`
	SizeBytes      int64      `json:"sizeBytes"`
	SHA256         string     `json:"sha256"` // of the PDF
}
