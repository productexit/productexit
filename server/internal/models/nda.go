package models

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

// NDA modes.
const (
	NDANone    = "none"
	NDABuiltin = "builtin"
	NDACustom  = "custom"
)

// NDAModes lists every NDA mode.
var NDAModes = []string{NDANone, NDABuiltin, NDACustom}

// Sections a seller can keep confidential until a buyer's NDA is approved.
const (
	NDASectionIdentity    = "identity"    // name, logo, socials, links, domain
	NDASectionSeller      = "seller"      // who the seller is: name, photo, profile
	NDASectionDescription = "description" // description and reason for selling
	NDASectionFinancials  = "financials"  // revenue, MRR history, costs, churn, NRR
	NDASectionTraction    = "traction"    // pre-revenue traction numbers
	NDASectionMedia       = "media"       // gallery images and video
	NDASectionTech        = "tech"        // tech stack, languages, services, repo stats
)

// NDASections lists every section, in the order shown to sellers.
var NDASections = []string{
	NDASectionIdentity, NDASectionSeller, NDASectionDescription, NDASectionFinancials,
	NDASectionTraction, NDASectionMedia, NDASectionTech,
}

// NDA signature statuses. NDAStatusNone means the viewer hasn't signed.
const (
	NDAStatusNone     = "none"
	NDAStatusPending  = "pending"
	NDAStatusApproved = "approved"
	NDAStatusDeclined = "declined"
)

// ConfidentialName replaces a product's name while its identity is hidden.
const ConfidentialName = "Confidential listing"

// ConfidentialSeller replaces the seller's name while the NDA hides who they are.
const ConfidentialSeller = "Confidential seller"

// MaxNDADocumentBytes caps an uploaded custom NDA.
const MaxNDADocumentBytes = 10 << 20

// NDASettings is how a product is gated. Hidden only applies when Mode is not none.
type NDASettings struct {
	Mode       string
	Hidden     []string
	DocumentID *uuid.UUID
}

// Required reports whether buyers must sign before hidden sections show.
func (s NDASettings) Required() bool { return s.Mode != NDANone && s.Mode != "" && len(s.Hidden) > 0 }

// Hides reports whether section is hidden from buyers who haven't been approved.
func (s NDASettings) Hides(section string) bool {
	return s.Required() && slices.Contains(s.Hidden, section)
}

// ListingNDA is the NDA state of a listing as the visitor sees it.
type ListingNDA struct {
	Kind   string   `json:"kind"`   // builtin | custom
	Hidden []string `json:"hidden"` // the sections the seller keeps confidential
	// Unlocked is true when the visitor sees everything: the seller, an
	// approved signer, or a party to a deal on the listing.
	Unlocked bool   `json:"unlocked"`
	Status   string `json:"status"` // none | pending | approved | declined
}

// StudioNDA is a product's NDA settings in the Studio.
type StudioNDA struct {
	Mode         string   `json:"mode"`
	Hidden       []string `json:"hidden"`
	DocumentName string   `json:"documentName"` // the custom NDA's file name; empty when none is uploaded
	PendingCount int      `json:"pendingCount"`
	// The upload check of the custom NDA (L-3): unchecked | clear | blanks |
	// unreadable, the blanks it found, and whether the seller confirmed them.
	DocumentCheck           string   `json:"documentCheck"`
	DocumentBlanks          []string `json:"documentBlanks"`
	DocumentBlanksConfirmed bool     `json:"documentBlanksConfirmed"`
}

// The outcomes of the blank check on a custom NDA.
const (
	NDACheckUnchecked  = "unchecked"
	NDACheckClear      = "clear"
	NDACheckBlanks     = "blanks"
	NDACheckUnreadable = "unreadable"
)

// NDAAgreement is the NDA a buyer is asked to sign.
type NDAAgreement struct {
	Kind string `json:"kind"`
	// Text is the full built-in agreement, or a short note for a custom one
	// (whose PDF is at /listings/{id}/nda/document).
	Text         string `json:"text"`
	DocumentName string `json:"documentName"`
	SellerName   string `json:"sellerName"`
	// DocumentHash identifies the built-in text, or the custom PDF (its SHA-256).
	// A signature sends it back.
	DocumentHash string `json:"documentHash"`
}

// NDASigner is the profile a seller reviews before approving an NDA.
type NDASigner struct {
	ID               uuid.UUID `json:"id"`
	DisplayName      string    `json:"displayName"`
	Headline         string    `json:"headline"`
	About            string    `json:"about"`
	Expertise        []string  `json:"expertise"`
	AvatarURL        string    `json:"avatarUrl"`
	MemberSince      time.Time `json:"memberSince"`
	IdentityVerified bool      `json:"identityVerified"`
	BackgroundClear  bool      `json:"backgroundClear"`
	ProductsBought   int       `json:"productsBought"`
}

// NDASignature is a signed NDA as the seller sees it.
type NDASignature struct {
	ID            uuid.UUID    `json:"id"`
	ProductID     uuid.UUID    `json:"productId"`
	ProductName   string       `json:"productName"`
	ListingID     uuid.UUID    `json:"listingId"`
	Kind          string       `json:"kind"`
	DocumentName  string       `json:"documentName"`
	AgreementText string       `json:"agreementText"`
	SignedName    string       `json:"signedName"`
	Status        string       `json:"status"`
	SignedAt      time.Time    `json:"signedAt"`
	DecidedAt     *time.Time   `json:"decidedAt"`
	Signer        NDASigner    `json:"signer"`
	Buyer         BuyerSummary `json:"buyer"`
}

// maskChannel strips a channel's hidden fields. It copies, so a shared value is never changed.
func (s NDASettings) maskChannel(c *ListingChannel) *ListingChannel {
	if c == nil {
		return nil
	}
	m := *c
	if s.Hides(NDASectionIdentity) {
		m.ChannelURL = nil
	}
	if s.Hides(NDASectionDescription) {
		m.ContentNotes = nil
	}
	if s.Hides(NDASectionTraction) {
		m.Subscribers, m.MonthlyViews = nil, nil
	}
	if s.Hides(NDASectionFinancials) {
		m.MonthlyRevenueCents, m.MonthlyProfitCents, m.RevenueReviewedAt = nil, nil, nil
	}
	return &m
}

// masked is the seller as buyers see them while the NDA hides who they are. The
// account id opens their profile, so the listing's own id takes its place. What
// could be matched to a public profile goes too: headline, photo, rating and
// the exact time they joined. The checks they passed stay.
func (p PublicSeller) masked(listingID uuid.UUID) PublicSeller {
	joined := p.MemberSince.UTC()
	return PublicSeller{
		ID: listingID, DisplayName: ConfidentialSeller, NameHidden: true,
		// Noon, so the month and year read the same in every time zone.
		MemberSince:  time.Date(joined.Year(), joined.Month(), 1, 12, 0, 0, 0, time.UTC),
		ProductsSold: p.ProductsSold, IdentityVerified: p.IdentityVerified, BackgroundClear: p.BackgroundClear,
	}
}

// MaskDetail strips every section s hides from a listing page.
func (s NDASettings) MaskDetail(d *ListingDetail) {
	d.Channel = s.maskChannel(d.Channel)
	if s.Hides(NDASectionIdentity) {
		d.Name = ConfidentialName
		d.LogoURL = ""
		d.Socials = []SocialLink{}
		d.Links = []LabeledLink{}
		for i := range d.Verifications {
			if d.Verifications[i].Kind == VerificationDomain {
				d.Verifications[i].Detail = "" // names the domain
			}
		}
	}
	if s.Hides(NDASectionSeller) {
		d.Seller = d.Seller.masked(d.ID)
	}
	if s.Hides(NDASectionDescription) {
		d.Description = ""
		d.SaleReason = ""
	}
	if s.Hides(NDASectionFinancials) {
		d.Metrics = ListingMetrics{RevenueSource: d.Metrics.RevenueSource, RevenueSyncedAt: d.Metrics.RevenueSyncedAt,
			RevenueVerifiedUntil: d.Metrics.RevenueVerifiedUntil}
		d.MRRHistory = []MRRPoint{}
		d.SaaSMetrics = []SaaSMetric{}
		d.MRRCaveats = []MRRCaveat{}
		for i := range d.Tech.Services {
			d.Tech.Services[i].MonthlyCostCents = nil
			d.Tech.Services[i].CostNote = ""
		}
	}
	if s.Hides(NDASectionTraction) {
		d.Traction = []TractionSignal{}
		d.Traffic = nil
	}
	if s.Hides(NDASectionMedia) {
		d.Images = []MediaImage{}
		d.Video = nil
	}
	if s.Hides(NDASectionTech) {
		d.TechStack = []string{}
		d.Tech = ListingTech{Languages: []Language{}, Services: []ProductService{}, CodeScanPassed: d.Tech.CodeScanPassed}
	}
}

// MaskSummary strips every section s hides from a marketplace card.
func (s NDASettings) MaskSummary(x *ListingSummary) {
	x.NDARequired = s.Required()
	x.Channel = s.maskChannel(x.Channel)
	if s.Hides(NDASectionIdentity) {
		x.Name = ConfidentialName
		x.LogoURL = ""
	}
	if s.Hides(NDASectionFinancials) {
		x.MRRCents = nil
		x.PayingCustomers = nil
	}
	if s.Hides(NDASectionTraction) {
		x.Traction = []TractionSignal{}
	}
	if s.Hides(NDASectionTech) {
		x.TechStack = []string{}
	}
}
