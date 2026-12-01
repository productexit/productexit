package models

import (
	"time"

	"github.com/google/uuid"
)

// What a signature record is a signature on.
const (
	SignatureDealAgreement    = "deal_agreement" // includes the letter of intent (kind "loi")
	SignatureLOIAmendment     = "loi_amendment"
	SignatureNDA              = "nda"
	SignatureSellerNote       = "seller_note"
	SignatureEarnout          = "earnout"
	SignatureHandoverContract = "handover_contract" // signed by the seller on a draft listing
)

// What a signature record's hash was taken over.
const (
	SignatureHashText = "text" // DocumentText
	SignatureHashPDF  = "pdf"  // the seller's NDA file, NDADocumentID
)

// SignatureRecord is the audit trail of one person signing one document. It
// holds the signer's IP address, so it never goes to the other party.
type SignatureRecord struct {
	ID             uuid.UUID
	Subject        string
	DealID         *uuid.UUID
	AgreementKind  string
	AmendmentID    *uuid.UUID
	NDASignatureID *uuid.UUID
	ListingID      *uuid.UUID
	SignerID       uuid.UUID
	SignerRole     string
	SignedName     string
	SignedAt       time.Time
	IP             string
	UserAgent      string
	ConsentVersion string
	DocumentText   string // the exact text the signer signed
	DocumentSHA256 string
	HashOf         string
	NDADocumentID  *uuid.UUID
	VoidedAt       *time.Time
	VoidReason     string
}
