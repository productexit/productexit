package models

import "time"

// Who may fill in a party blank in the deal agreements.
const (
	FillerBuyer  = "buyer"
	FillerSeller = "seller"
	FillerEither = "either"
)

// Kinds of blank left in a generated document.
const (
	// BlankParty is a fact the parties supply (a legal name, an address). Deal
	// agreement blanks of this kind are filled in the deal room; letter of
	// intent ones by editing the letter.
	BlankParty = "party"
	// BlankCounsel needs wording from a lawyer and can't be filled by the parties.
	BlankCounsel = "counsel"
	// BlankSystem is filled from the deal's own data; one left over means that
	// data is missing.
	BlankSystem = "system"
)

// AgreementBlank is one blank still in an agreement's text.
type AgreementBlank struct {
	Text  string `json:"text"`
	Class string `json:"class"` // party | counsel | system
	// FieldKey names the deal-room field that fills it; empty when the parties
	// can't fill it there.
	FieldKey string `json:"fieldKey,omitempty"`
}

// AgreementField is a party-supplied value for a blank in the deal agreements.
type AgreementField struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Filler string `json:"filler"` // buyer | seller | either
	// Multiline is true for addresses.
	Multiline bool   `json:"multiline"`
	Value     string `json:"value"`
	// EnteredByRole and EnteredByName say who typed the value; nil when empty.
	EnteredByRole *string    `json:"enteredByRole"`
	EnteredByName *string    `json:"enteredByName"`
	UpdatedAt     *time.Time `json:"updatedAt"`
	// Agreements are the kinds whose template has this blank.
	Agreements []string `json:"agreements"`
	// Locked is true once anyone has signed one of those agreements.
	Locked bool `json:"locked"`
}
