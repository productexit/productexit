package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// The consent to sign electronically that every signer gives (ESIGN/UETA). This
// is the only copy of the wording: the web app fetches it. It is a draft that
// counsel has not approved. Change ESignConsentVersion whenever the text
// changes, because each signature records the version the signer agreed to.
const (
	ESignConsentVersion = "draft-2026-11-30.2"
	ESignConsentText    = "[Draft wording, pending legal review] I agree to use electronic records and signatures for this document. " +
		"My typed name is my signature and has the same effect as signing on paper, to the extent the law allows. " +
		"I can read what I sign before I sign it. Once everyone required to sign a sale document or NDA has signed, " +
		"Product Exit emails me a PDF copy with an audit certificate and keeps it for me to download. " +
		"If I don't agree, I will not sign here."
)

// Error codes the signing surfaces return.
const (
	CodeESignConsentRequired    = "ESIGN_CONSENT_REQUIRED"
	CodeESignConsentOutdated    = "ESIGN_CONSENT_OUTDATED"
	CodeDocumentHasPlaceholders = "DOCUMENT_HAS_PLACEHOLDERS"
)

var (
	errESignConsentRequired = apierr.New(http.StatusBadRequest, CodeESignConsentRequired,
		"Agree to sign electronically before you sign.")
	errESignConsentOutdated = apierr.New(http.StatusConflict, CodeESignConsentOutdated,
		"The electronic signature consent has changed. Reload the page, read it, and sign again.")
	errDocumentHasPlaceholders = apierr.New(http.StatusConflict, CodeDocumentHasPlaceholders,
		"This document still has points in [SQUARE BRACKETS] that haven't been filled in, so it can't be signed yet. Contact Product Exit.")
)

// Signing is what a signer sends with every signature. IP and UserAgent come
// from the request, never from the body.
type Signing struct {
	SignedName               string `json:"signedName"`
	ElectronicRecordsConsent bool   `json:"electronicRecordsConsent"`
	ConsentVersion           string `json:"consentVersion"`
	IP                       string `json:"-"`
	UserAgent                string `json:"-"`
}

// checkConsent refuses a signature without consent to the current wording.
func (s Signing) checkConsent() error {
	if !s.ElectronicRecordsConsent {
		return errESignConsentRequired
	}
	if s.ConsentVersion != ESignConsentVersion {
		return errESignConsentOutdated
	}
	return nil
}

// The blanks the built-in documents leave for counsel or the parties. They are
// matched exactly, so brackets someone typed (a product called "Acme [Beta]")
// and Markdown links don't count. TestTemplatePlaceholdersAreListed fails when
// a template gains a bracketed blank that isn't here. The signature lines
// "[signature]" and "[date]" of an unsigned letter are not blanks.
var templatePlaceholders = []string{
	"[BUYER LEGAL NAME AND ADDRESS]",
	"[SELLER LEGAL NAME AND ADDRESS]",
	"[COMPANY LEGAL NAME]",
	"[COMPANY REGISTRATION NUMBER]",
	"[NUMBER AND CLASS OF SHARES, AND THE PERCENTAGE OF THE COMPANY THEY REPRESENT]",
	"[JURISDICTION OF REGISTRATION]",
	"[TARGET CLOSE DATE]",
	"[PRICE]",
	"[deal reference]",
	"[price]",
	"[governing law]",
	"[target close date]",
	"[new end date]",
	ndaRecipientPlaceholder,
	ndaDatePlaceholder,
}

// Every "[SOMETHING: to be agreed by the parties]" blank.
var toBeAgreedPlaceholder = regexp.MustCompile(`\[[A-Z][^\[\]\n]*: to be agreed by the parties\]`)

// hasPlaceholders reports whether a document still has a blank from a template.
func hasPlaceholders(text string) bool {
	if toBeAgreedPlaceholder.MatchString(text) {
		return true
	}
	for _, p := range templatePlaceholders {
		if strings.Contains(text, p) {
			return true
		}
	}
	return false
}

// signedDocument is what one signature is on.
type signedDocument struct {
	subject        string
	dealID         *uuid.UUID
	agreementKind  string
	amendmentID    *uuid.UUID
	ndaSignatureID *uuid.UUID
	listingID      *uuid.UUID
	role           string // buyer or seller
	text           string // the exact text being signed
	// Set when the signer signs a file the text only describes.
	file   []byte
	fileID *uuid.UUID
}

// recordSignature writes the audit trail of one signature. Every signing path
// calls it inside the transaction that stores the signature, so an error here
// leaves nothing signed. blockPlaceholders (on in production) refuses a
// document that still has template blanks.
func recordSignature(ctx context.Context, tx repos.DBTX, blockPlaceholders bool, signerID uuid.UUID, name string, s Signing, doc signedDocument) error {
	if err := s.checkConsent(); err != nil {
		return err
	}
	if blockPlaceholders && hasPlaceholders(doc.text) {
		return errDocumentHasPlaceholders
	}
	hashed, hashOf := []byte(doc.text), models.SignatureHashText
	if doc.fileID != nil {
		hashed, hashOf = doc.file, models.SignatureHashPDF
	}
	sum := sha256.Sum256(hashed)
	return repos.InsertSignatureRecord(ctx, tx, models.SignatureRecord{
		Subject: doc.subject, DealID: doc.dealID, AgreementKind: doc.agreementKind, AmendmentID: doc.amendmentID,
		NDASignatureID: doc.ndaSignatureID, ListingID: doc.listingID, SignerID: signerID, SignerRole: doc.role,
		SignedName: name, IP: s.IP, UserAgent: s.UserAgent, ConsentVersion: s.ConsentVersion,
		DocumentText: doc.text, DocumentSHA256: hex.EncodeToString(sum[:]), HashOf: hashOf, NDADocumentID: doc.fileID,
	})
}

// WithPlaceholderBlock refuses signatures on documents that still have template
// blanks. app.go turns it on in production.
func (s *DealService) WithPlaceholderBlock(on bool) *DealService {
	s.blockPlaceholders = on
	return s
}

// WithPlaceholderBlock is DealService.WithPlaceholderBlock for accepting offers.
func (s *OfferService) WithPlaceholderBlock(on bool) *OfferService {
	s.blockPlaceholders = on
	return s
}

// WithPlaceholderBlock is DealService.WithPlaceholderBlock for the seller's signatures in Studio.
func (s *StudioService) WithPlaceholderBlock(on bool) *StudioService {
	s.blockPlaceholders = on
	return s
}

// WithPlaceholderBlock is DealService.WithPlaceholderBlock for NDAs.
func (s *NDAService) WithPlaceholderBlock(on bool) *NDAService {
	s.blockPlaceholders = on
	return s
}

// WithPlaceholderBlock is DealService.WithPlaceholderBlock for seller notes and earnouts.
func (s *DealStructuresService) WithPlaceholderBlock(on bool) *DealStructuresService {
	s.blockPlaceholders = on
	return s
}
