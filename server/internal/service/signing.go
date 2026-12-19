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

// The consent to sign electronically that every signer gives (ESIGN Act,
// 15 U.S.C. 7001(c), and UETA). This is the only copy of the wording: the web
// app fetches it and shows it before the signature box. It is a complete draft
// written without counsel (L-3). Change ESignConsentVersion whenever the text
// changes, because each signature records the version the signer agreed to and
// a signature against an older version is refused. Paragraphs are separated by
// a blank line.
const (
	ESignConsentVersion = "2026-12-03.1"
	ESignConsentText    = `Consent to electronic records and signatures

What this covers. By ticking this box I agree that Product Exit may give me, and I may sign, the documents for this transaction electronically: deal agreements, letters of intent and their amendments, non-disclosure agreements, seller notes, earnouts and handover terms, together with the notices, signature certificates and executed copies that go with them. My consent covers this document and every other document I sign on Product Exit until I withdraw it.

My signature. My typed name is my signature and has the same legal effect as signing on paper, to the extent the law allows. I can read the whole document before I sign, and the text I sign is the text that is kept. With my signature Product Exit records the date and time, my IP address and my browser, and keeps them in the signature certificate.

My copies. Once everyone required to sign a sale document or NDA has signed, Product Exit emails me a PDF copy with a signature certificate and keeps it for me to download from the signed documents list on my account's data page and in the deal room, also after the deal ends or my account is deleted.

Paper copies. I can ask for a paper copy of any document I signed electronically, free of charge, by emailing support@productexit.com from the address on my account or through the Help page. Asking for a paper copy does not withdraw my consent.

Withdrawing consent. I can withdraw this consent at any time, free of charge, by emailing support@productexit.com, or simply by not signing. Withdrawing does not affect the validity of anything I signed before. Because Product Exit signs documents only electronically, after withdrawing I cannot sign documents on Product Exit, so a deal that needs my signature cannot go ahead here.

Keeping my details current. Documents and notices are sent to the email address on my account. I will keep it current by changing it on my profile page; a new address has to be confirmed before it is used.

What I need. To receive, read and keep electronic records I need an internet connection; a current version of Chrome, Firefox, Safari or Edge with JavaScript and cookies enabled; an email account that can receive messages and attachments up to 10 MB; software that opens PDF files; and somewhere to save files or a printer. If these requirements change in a way that could stop me reading or keeping my records, Product Exit will tell me and ask for my consent again before I sign anything else.

I confirm that I can open and read this consent on my device, which shows that I can access the electronic records described here. If I don't agree, I will not sign here.`
)

// Error codes the signing surfaces return.
const (
	CodeESignConsentRequired    = "ESIGN_CONSENT_REQUIRED"
	CodeESignConsentOutdated    = "ESIGN_CONSENT_OUTDATED"
	CodeDocumentHasPlaceholders = "DOCUMENT_HAS_PLACEHOLDERS"
	CodeDocumentHashRequired    = "DOCUMENT_HASH_REQUIRED"
	CodeDocumentChanged         = "DOCUMENT_CHANGED"
)

var (
	errESignConsentRequired = apierr.New(http.StatusBadRequest, CodeESignConsentRequired,
		"Agree to sign electronically before you sign.")
	errESignConsentOutdated = apierr.New(http.StatusConflict, CodeESignConsentOutdated,
		"The electronic signature consent has changed. Reload the page, read it, and sign again.")
	// Only a client that predates documentHash gets this one: a tab left open over a release.
	errDocumentHashRequired = apierr.New(http.StatusBadRequest, CodeDocumentHashRequired,
		"Reload the page and review the document before you sign.")
	errDocumentChanged = apierr.New(http.StatusConflict, CodeDocumentChanged,
		"This document changed since you opened it. Review it again before you sign.")
)

// Signing is what a signer sends with every signature. IP and UserAgent come
// from the request, never from the body.
type Signing struct {
	SignedName               string `json:"signedName"`
	ElectronicRecordsConsent bool   `json:"electronicRecordsConsent"`
	ConsentVersion           string `json:"consentVersion"`
	// DocumentHash is the documentHash the API returned with the document the
	// signer was shown. checkDocument says where it is required.
	DocumentHash string `json:"documentHash"`
	IP           string `json:"-"`
	UserAgent    string `json:"-"`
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

// documentHash is the version of a document, sent with its text and back with a
// signature on it. Where the text shown can differ from the text recorded (a
// date, the signer's own name), hash the terms without them on both sides.
func documentHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// checkDocument refuses a signature on terms the signer wasn't shown: someone
// else changed the document after they opened it. doc must have been read in
// the signing transaction, under the lock its writers take.
func (s Signing) checkDocument(doc signedDocument) error {
	// The handover contract in Studio is made from the terms in the seller's own request.
	if doc.termsFixed || doc.subject == models.SignatureHandoverContract {
		return nil
	}
	if s.DocumentHash == "" {
		return errDocumentHashRequired
	}
	current := doc.shownHash
	if current == "" {
		current = documentHash(doc.text)
	}
	if s.DocumentHash != current {
		return errDocumentChanged
	}
	return nil
}

// The blanks the built-in documents leave for the parties or fill from the deal
// (agreement_fields.go says which are which, and which the parties fill in the
// deal room; since L-3 no template leaves one for counsel). They are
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
	placeholderLaw,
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
	// shownHash is the hash sent with the document as displayed. Empty means
	// the text itself was displayed.
	shownHash string
	// termsFixed skips that comparison. Set it only when nobody else can have
	// changed the terms since the signer read them, and say why.
	termsFixed bool
	// Set when the signer signs a file the text only describes.
	file   []byte
	fileID *uuid.UUID
}

// recordSignature writes the audit trail of one signature. Every signing path
// calls it inside the transaction that stores the signature, so an error here
// leaves nothing signed. It refuses a signature that doesn't name the version
// of the document being signed (checkDocument), so a new path has to show one.
// blockPlaceholders (on in production) refuses a
// document that still has template blanks.
func recordSignature(ctx context.Context, tx repos.DBTX, blockPlaceholders bool, signerID uuid.UUID, name string, s Signing, doc signedDocument) error {
	if err := s.checkConsent(); err != nil {
		return err
	}
	if err := s.checkDocument(doc); err != nil {
		return err
	}
	if blockPlaceholders && hasPlaceholders(doc.text) {
		return placeholderError(doc.text)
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
