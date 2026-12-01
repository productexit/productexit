package models

import (
	"time"

	"github.com/google/uuid"
)

// Legal document kinds.
const (
	LegalTerms         = "terms"
	LegalPrivacy       = "privacy"
	LegalFees          = "fees"
	LegalAcceptableUse = "acceptable_use"
	LegalCookies       = "cookies"
)

// LegalKinds lists every kind, in the order the footer shows them.
var LegalKinds = []string{LegalTerms, LegalPrivacy, LegalFees, LegalAcceptableUse, LegalCookies}

// LegalSlug is a kind as it appears in a URL (/legal/acceptable-use).
func LegalSlug(kind string) string {
	if kind == LegalAcceptableUse {
		return "acceptable-use"
	}
	return kind
}

// LegalKindFromSlug reverses LegalSlug. ok is false for an unknown slug.
func LegalKindFromSlug(slug string) (string, bool) {
	if slug == "acceptable-use" {
		return LegalAcceptableUse, true
	}
	return slug, Valid(slug, LegalKinds)
}

// LegalTitle is a kind as people read it.
func LegalTitle(kind string) string {
	switch kind {
	case LegalTerms:
		return "Terms of Service"
	case LegalPrivacy:
		return "Privacy Policy"
	case LegalFees:
		return "Fees"
	case LegalAcceptableUse:
		return "Acceptable Use Policy"
	case LegalCookies:
		return "Cookie Policy"
	}
	return kind
}

// LegalVersionRef is one version of a document, without its text.
type LegalVersionRef struct {
	ID                   uuid.UUID  `json:"id"`
	Version              int        `json:"version"`
	EffectiveAt          time.Time  `json:"effectiveAt"`
	PublishedAt          *time.Time `json:"publishedAt"`
	RequiresReacceptance bool       `json:"requiresReacceptance"`
}

// LegalSummary is a document's current version, for the footer and signup.
type LegalSummary struct {
	Kind        string    `json:"kind"`
	Title       string    `json:"title"`
	Version     int       `json:"version"`
	EffectiveAt time.Time `json:"effectiveAt"`
}

// LegalDocument is one version of a legal document with its text.
type LegalDocument struct {
	LegalVersionRef
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Body is Markdown, with the {{...}} placeholders filled in.
	Body string `json:"body"`
	// Versions lists every published version, newest first.
	Versions []LegalVersionRef `json:"versions"`
	// Current is true when this is the version in force now.
	Current bool `json:"current"`
	// Upcoming is a published version that takes effect later, or null.
	Upcoming *LegalVersionRef `json:"upcoming"`
}

// AdminLegalDocument is a version as an admin edits it.
type AdminLegalDocument struct {
	LegalVersionRef
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Body         string `json:"body"`         // as written, placeholders intact
	RenderedBody string `json:"renderedBody"` // as readers will see it
	Draft        bool   `json:"draft"`
}

// PendingLegal is a document a user still has to accept.
type PendingLegal struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	Title       string    `json:"title"`
	Version     int       `json:"version"`
	EffectiveAt time.Time `json:"effectiveAt"`
}
