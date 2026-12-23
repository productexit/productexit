package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Offer statuses.
const (
	OfferPending   = "pending"
	OfferAccepted  = "accepted"
	OfferDeclined  = "declined"
	OfferWithdrawn = "withdrawn"
)

// Deal statuses. See docs/TECH_STACK.md for the state machine.
const (
	DealLOI                = "loi"
	DealDueDiligence       = "due_diligence"
	DealAwaitingSignatures = "awaiting_signatures"
	DealAwaitingFunding    = "awaiting_funding"
	DealHandover           = "handover_in_progress"
	DealInspection         = "inspection"
	DealCompleted          = "completed"
	DealDisputed           = "disputed"
	DealCancelled          = "cancelled"
	DealRefunded           = "refunded"
)

// Agreement kinds signed for every deal. The handover contract is last.
const AgreementNonCompeteSupport = "non_compete_support"

// AgreementSharePurchase replaces asset_purchase and ip_assignment in a share sale (epic 28.1).
const AgreementSharePurchase = "share_purchase"

// Sale types. A listing accepts one or both; an offer or deal is one of them.
const (
	SaleAsset = "asset"
	SaleShare = "share"
)

// ShareAgreementKinds are the agreements for a share sale.
var ShareAgreementKinds = []string{AgreementSharePurchase, "transition_services", AgreementNonCompeteSupport}

// AllAgreementKinds is every kind a deal can hold, for validating a signature.
var AllAgreementKinds = []string{"asset_purchase", "ip_assignment", "transition_services", AgreementNonCompeteSupport, AgreementSharePurchase}

// AgreementKindsFor returns the agreements a deal of this sale type carries.
func AgreementKindsFor(saleType string) []string {
	if saleType == SaleShare {
		return ShareAgreementKinds
	}
	return AgreementKinds
}

// EscrowCents is the part of the price paid through escrow at close: the upfront
// amount when there is a seller note, otherwise the whole price (epic 28.2).
func (d Deal) EscrowCents() int64 {
	if d.UpfrontCents != nil {
		return *d.UpfrontCents
	}
	return d.AmountCents
}

const AgreementLOI = "loi"

// AgreementKinds are the binding contracts created with every deal. The letter
// of intent is stored beside them once it is signed, and is not one of these.
var AgreementKinds = []string{"asset_purchase", "ip_assignment", "transition_services", AgreementNonCompeteSupport}

// AgreementOrder is the order a deal room lists agreements, LOI last.
var AgreementOrder = []string{"asset_purchase", "ip_assignment", "transition_services", AgreementNonCompeteSupport, AgreementLOI}

// Deal event kinds (deal_events.kind).
const (
	EventDealOpened           = "deal_opened"
	EventAgreementSigned      = "agreement_signed"
	EventAgreementsComplete   = "agreements_complete"
	EventFunded               = "funded"
	EventItemSent             = "item_sent"
	EventItemUnsent           = "item_unsent"
	EventItemConfirmed        = "item_confirmed"
	EventItemUnconfirmed      = "item_unconfirmed"
	EventRepoTransferVerified = "repo_transfer_verified"
	EventInspectionStarted    = "inspection_started"
	EventIssueRaised          = "issue_raised"
	EventAuctionWon           = "auction_won"
	EventEscrowStarted        = "escrow_started"
	EventEscrowCancelled      = "escrow_cancelled"
	EventEscrowReleased       = "escrow_released"
	EventEscrowRefunded       = "escrow_refunded"
	EventLOIEdited            = "loi_edited"
	EventLOISigned            = "loi_signed"
	EventLOIExecuted          = "loi_executed"
	EventExclusivityProposed  = "exclusivity_proposed"
	EventExclusivityExtended  = "exclusivity_extended"
	EventExclusivityReminder  = "exclusivity_reminder"
	EventProceedRequested     = "proceed_requested"
	EventProceedConfirmed     = "proceed_confirmed"
	EventDealWalkedAway       = "deal_walked_away"
	// EventAgreementsReissued records signatures removed because their agreement had no text.
	EventAgreementsReissued = "agreements_reissued"
	// EventAgreementsUpdated records unsigned agreements rewritten from new templates by Product Exit.
	EventAgreementsUpdated = "agreements_updated"
	// EventAgreementFieldSet records a party filling in (or clearing) a blank in the agreements.
	EventAgreementFieldSet = "agreement_field_set"
)

// PaymentCashAtClose is the only payment structure until seller financing and
// earnouts exist. The LOI records it so those can be added later.
const PaymentCashAtClose = "cash_at_close"

// Escrow transaction statuses (escrow_transactions.status).
const (
	EscrowPending   = "pending"
	EscrowFunded    = "funded"
	EscrowReleased  = "released"
	EscrowRefunded  = "refunded"
	EscrowCancelled = "cancelled"
)

// EscrowProviderEscrowCom is Escrow.com.
const EscrowProviderEscrowCom = "escrow_com"

// Escrow is the deal's latest escrow transaction, mirrored from the provider.
type Escrow struct {
	Provider      string     `json:"provider"`
	TransactionID string     `json:"transactionId"`
	Reference     string     `json:"reference"`
	Status        string     `json:"status"`
	BuyerAgreed   bool       `json:"buyerAgreed"`
	SellerAgreed  bool       `json:"sellerAgreed"`
	URL           string     `json:"url"`
	SyncedAt      *time.Time `json:"syncedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// Deal sources.
const (
	DealFromOffer   = "offer"
	DealFromAuction = "auction"
)

// Offer is a buyer's offer on a listing.
type Offer struct {
	// ID is the latest offer of the thread: the one to act on.
	ID        uuid.UUID `json:"id"`
	ListingID uuid.UUID `json:"listingId"`
	// AssetType is what is being sold; it sets the shortest inspection.
	AssetType   string     `json:"assetType"`
	ProductName string     `json:"productName"`
	BuyerName   string     `json:"buyerName"`
	AmountCents int64      `json:"amountCents"`
	Currency    string     `json:"currency"`
	Message     string     `json:"message"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	DecidedAt   *time.Time `json:"decidedAt"`
	DealID      *uuid.UUID `json:"dealId"`
	// PausedAt is set while the seller is in exclusive talks. The offer stays
	// pending and its expiry is frozen until the talks end.
	PausedAt *time.Time `json:"pausedAt"`

	// The negotiation this offer belongs to.
	ThreadID uuid.UUID `json:"threadId"`
	// ProposedBy is who made this proposal; Awaiting is who must answer it
	// while it is pending (empty once it is decided).
	ProposedBy string     `json:"proposedBy"`
	Awaiting   string     `json:"awaiting"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	// ProposedInspectionDays and ProposedSupportDays are the terms this proposal
	// asks for (nil keeps the platform's and the listing's). They are named apart
	// from a received offer's supportDays, which is the listing's own.
	InspectionDays *int   `json:"proposedInspectionDays"`
	SupportDays    *int   `json:"proposedSupportDays"`
	TermsNote      string `json:"termsNote"`
	// Round counts the proposals in the thread so far.
	Round   int         `json:"round"`
	History []OfferStep `json:"history"`
}

// OfferStep is one proposal in a thread, oldest first in Offer.History.
type OfferStep struct {
	ID             uuid.UUID `json:"id"`
	ProposedBy     string    `json:"proposedBy"`
	AmountCents    int64     `json:"amountCents"`
	Message        string    `json:"message"`
	InspectionDays *int      `json:"inspectionDays"`
	SupportDays    *int      `json:"supportDays"`
	TermsNote      string    `json:"termsNote"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"createdAt"`
}

// Offer statuses beyond pending, accepted, declined and withdrawn.
const (
	OfferCountered = "countered"
	OfferExpired   = "expired"
)

// Party is a deal participant as the other side sees them.
type Party struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
}

// DealSummary is a row in "My deals".
type DealSummary struct {
	ID          uuid.UUID `json:"id"`
	Reference   string    `json:"reference"`
	ProductName string    `json:"productName"`
	Role        string    `json:"role"` // buyer | seller
	Status      string    `json:"status"`
	AmountCents int64     `json:"amountCents"`
	Currency    string    `json:"currency"`
	Counterpart Party     `json:"counterpart"`
	CreatedAt   time.Time `json:"createdAt"`
}

// HandoverItem is one asset on the transfer checklist.
type HandoverItem struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	Code        string     `json:"code"`
	Title       string     `json:"title"`
	Detail      string     `json:"detail"`
	SentAt      *time.Time `json:"sentAt"`
	SellerNote  string     `json:"sellerNote"`
	ConfirmedAt *time.Time `json:"confirmedAt"`
}

// Agreement is a contract both parties sign. Body is its frozen text; one with
// no text (deals older than the templates) can't be signed. A signature is the
// name the party typed.
type Agreement struct {
	Kind             string     `json:"kind"`
	Body             string     `json:"body"`
	BuyerSignedAt    *time.Time `json:"buyerSignedAt"`
	SellerSignedAt   *time.Time `json:"sellerSignedAt"`
	BuyerSignedName  string     `json:"buyerSignedName"`
	SellerSignedName string     `json:"sellerSignedName"`
	// DocumentHash identifies Body. A signature sends it back.
	DocumentHash string `json:"documentHash"`
	// Blanks are the [BRACKETED] blanks still in Body (L-3).
	Blanks []AgreementBlank `json:"blanks"`
}

// Activity is a message or a system event in the deal room feed.
type Activity struct {
	ID        string          `json:"id"`   // "m-<id>" or "e-<id>"
	Type      string          `json:"type"` // message | event
	Kind      string          `json:"kind"` // event kind; "message" for messages
	ActorName *string         `json:"actorName"`
	Body      string          `json:"body"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"createdAt"`
}

// Issue is an open dispute.
type Issue struct {
	Reason       string    `json:"reason"`
	OpenedByName string    `json:"openedByName"`
	OpenedAt     time.Time `json:"openedAt"`
}

// Deal is the deal room.
// CaseStudyConsent is each party's consent to a success story about the deal.
type CaseStudyConsent struct {
	Mine   bool `json:"mine"`
	Theirs bool `json:"theirs"`
}

type Deal struct {
	ID                  uuid.UUID      `json:"id"`
	Reference           string         `json:"reference"`
	Status              string         `json:"status"`
	Source              string         `json:"source"` // offer | auction
	ViewerRole          string         `json:"viewerRole"`
	ListingID           uuid.UUID      `json:"listingId"`
	ProductName         string         `json:"productName"`
	Buyer               Party          `json:"buyer"`
	Seller              Party          `json:"seller"`
	AmountCents         int64          `json:"amountCents"`
	AskingPriceCents    int64          `json:"askingPriceCents"`
	Currency            string         `json:"currency"`
	FeeBps              int            `json:"feeBps"`
	FeeCents            int64          `json:"feeCents"`
	EscrowHeldCents     int64          `json:"escrowHeldCents"`
	InspectionDays      int            `json:"inspectionDays"`
	SupportDays         int            `json:"supportDays"`
	NonCompeteMonths    int            `json:"nonCompeteMonths"`
	CreatedAt           time.Time      `json:"createdAt"`
	AgreementsSignedAt  *time.Time     `json:"agreementsSignedAt"`
	FundedAt            *time.Time     `json:"fundedAt"`
	InspectionStartedAt *time.Time     `json:"inspectionStartedAt"`
	InspectionEndsAt    *time.Time     `json:"inspectionEndsAt"`
	CompletedAt         *time.Time     `json:"completedAt"`
	Items               []HandoverItem `json:"items"`
	Agreements          []Agreement    `json:"agreements"`
	// AgreementFields are the blanks the parties fill in before signing, and
	// BlanksBlockSigning is true when a blank left in a document refuses its
	// signature (production).
	AgreementFields    []AgreementField `json:"agreementFields"`
	BlanksBlockSigning bool             `json:"blanksBlockSigning"`
	Activity           []Activity       `json:"activity"`
	OpenIssue          *Issue           `json:"openIssue"`
	// Escrow is null until funding starts. EscrowAvailable says whether
	// online funding is configured on this server.
	Escrow          *Escrow `json:"escrow"`
	EscrowAvailable bool    `json:"escrowAvailable"`

	// UsesLOI is true when this deal opened on a letter of intent. LOI is the
	// draft (or the frozen signed text) and is null otherwise.
	UsesLOI            bool          `json:"usesLoi"`
	LOI                *LOI          `json:"loi"`
	DDEndsAt           *time.Time    `json:"ddEndsAt"`
	ExclusivityEndsAt  *time.Time    `json:"exclusivityEndsAt"`
	ProceedRequestedAt *time.Time    `json:"proceedRequestedAt"`
	OpenAmendment      *LOIAmendment `json:"openAmendment"`

	// Internal: used by the service, not serialized.
	BuyerID             uuid.UUID  `json:"-"`
	SellerID            uuid.UUID  `json:"-"`
	StatusBeforeDispute *string    `json:"-"`
	LOIAssets           string     `json:"-"`
	DDDays              int        `json:"-"`
	ExclusivityDays     int        `json:"-"`
	TargetClose         *time.Time `json:"-"`
	LOIConditions       string     `json:"-"`
	GoverningLaw        string     `json:"-"`
	LOISupportDays      int        `json:"-"`
	PaymentStructure    string     `json:"-"`
	// SaleType is asset or share (epic 28.1).
	SaleType string `json:"saleType"`
	// AssetType is what is being sold; it shapes the agreements.
	AssetType string `json:"assetType"`
	// Sale visibility on /sold (epic 29.1). The seller answers once the deal
	// completes. SaleIdentityConfidential means an NDA hides the name, so only
	// anonymous or hidden is allowed.
	SaleVisibility           string `json:"saleVisibility"`
	SaleVisibilityAnswered   bool   `json:"saleVisibilityAnswered"`
	SaleIdentityConfidential bool   `json:"saleIdentityConfidential"`
	// CaseStudyConsent is whether the viewer and the counterparty agree to a success story.
	CaseStudyConsent CaseStudyConsent `json:"caseStudyConsent"`
	SellerConsentAt  *time.Time       `json:"-"`
	BuyerConsentAt   *time.Time       `json:"-"`
	// UpfrontCents is the part paid through escrow when there is a seller note; nil means the whole price.
	UpfrontCents        *int64     `json:"upfrontCents"`
	LOIBuyerSignedAt    *time.Time `json:"-"`
	LOISellerSignedAt   *time.Time `json:"-"`
	LOIBuyerSignedName  string     `json:"-"`
	LOISellerSignedName string     `json:"-"`
}

// LOI is the letter of intent on a deal. Text is the draft until both parties
// sign, then the exact text that was signed.
type LOI struct {
	AmountCents      int64      `json:"amountCents"`
	PaymentStructure string     `json:"paymentStructure"`
	Assets           string     `json:"assets"`
	DDDays           int        `json:"ddDays"`
	ExclusivityDays  int        `json:"exclusivityDays"`
	TargetClose      string     `json:"targetClose"`
	SupportDays      int        `json:"supportDays"`
	Conditions       string     `json:"conditions"`
	GoverningLaw     string     `json:"governingLaw"`
	BuyerSignedAt    *time.Time `json:"buyerSignedAt"`
	SellerSignedAt   *time.Time `json:"sellerSignedAt"`
	BuyerSignedName  string     `json:"buyerSignedName"`
	SellerSignedName string     `json:"sellerSignedName"`
	Text             string     `json:"text"`
	TextVersion      int        `json:"textVersion"`
	// DocumentHash identifies the terms in Text, without its signature lines. A
	// signature sends it back.
	DocumentHash string `json:"documentHash"`
}

// LOIAmendment is an unsigned proposal to extend exclusivity. It leaves the
// response once both parties have signed and the new end date is applied.
type LOIAmendment struct {
	ID                uuid.UUID  `json:"id"`
	ExclusivityEndsAt time.Time  `json:"exclusivityEndsAt"`
	Body              string     `json:"body"`
	ProposedBy        string     `json:"proposedBy"`
	BuyerSignedAt     *time.Time `json:"buyerSignedAt"`
	SellerSignedAt    *time.Time `json:"sellerSignedAt"`
	BuyerSignedName   string     `json:"buyerSignedName"`
	SellerSignedName  string     `json:"sellerSignedName"`
	// DocumentHash identifies Body. A signature sends it back.
	DocumentHash string `json:"documentHash"`
}
