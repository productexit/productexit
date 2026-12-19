package models

// DealStructures is everything the deal room shows about the deal's shape:
// the sale type, disclosure, seller note, earnout and transition plan.
type DealStructures struct {
	SaleType        string               `json:"saleType"`
	Disclosure      *SaleDisclosure      `json:"disclosure"`
	SellerNote      *SellerNote          `json:"sellerNote"`
	Installments    []Installment        `json:"installments"`
	Earnout         *Earnout             `json:"earnout"`
	Measurements    []EarnoutMeasurement `json:"measurements"`
	TransitionPlan  *TransitionPlan      `json:"transitionPlan"`
	SupportSessions []SupportSession     `json:"supportSessions"`
}

// SaleDisclosure is the seller's statement for a share sale.
type SaleDisclosure struct {
	Jurisdiction string `json:"jurisdiction"`
	ConfirmedAt  string `json:"confirmedAt"`
}

// SellerNote is a part of the price paid over time rather than at close.
type SellerNote struct {
	PrincipalCents   int64  `json:"principalCents"`
	RateBps          int    `json:"rateBps"`
	TermMonths       int    `json:"termMonths"`
	Frequency        string `json:"frequency"`
	Status           string `json:"status"`
	UpfrontCents     int64  `json:"upfrontCents"`
	DeferredFeeCents int64  `json:"deferredFeeCents"`
	AcceptedName     string `json:"acceptedName"`
	AcceptedAt       string `json:"acceptedAt"`
	// BuyerSignedName and BuyerSignedAt are the buyer's countersignature. Escrow
	// opens only once both are set.
	BuyerSignedName string `json:"buyerSignedName"`
	BuyerSignedAt   string `json:"buyerSignedAt"`
	// DocumentText is the note the next signer reads and signs. DocumentHash
	// identifies it (without a proposal's due dates); a signature sends it back.
	DocumentText string `json:"documentText"`
	DocumentHash string `json:"documentHash"`
}

// Installment is one scheduled payment of a seller note.
type Installment struct {
	ID                string  `json:"id"`
	Seq               int     `json:"seq"`
	DueOn             string  `json:"dueOn"`
	PrincipalCents    int64   `json:"principalCents"`
	InterestCents     int64   `json:"interestCents"`
	AmountCents       int64   `json:"amountCents"`
	BuyerConfirmedAt  *string `json:"buyerConfirmedAt"`
	SellerConfirmedAt *string `json:"sellerConfirmedAt"`
	PaidAt            *string `json:"paidAt"`
}

// Earnout is the part of the price that depends on the business after close.
type Earnout struct {
	Kind           string  `json:"kind"` // revenue_share | mrr_target
	PercentBps     *int    `json:"percentBps"`
	TargetMRRCents *int64  `json:"targetMrrCents"`
	AmountCents    *int64  `json:"amountCents"`
	Months         int     `json:"months"`
	IntervalMonths int     `json:"intervalMonths"`
	Status         string  `json:"status"`
	AcceptedAt     *string `json:"acceptedAt"`
	AcceptedName   string  `json:"acceptedName"`
	// DocumentText is the earnout as the seller reads and signs it. DocumentHash
	// identifies its terms; a signature sends it back.
	DocumentText string `json:"documentText"`
	DocumentHash string `json:"documentHash"`
}

// EarnoutMeasurement is one measurement date and the payment it produced.
type EarnoutMeasurement struct {
	ID                   string  `json:"id"`
	Seq                  int     `json:"seq"`
	MeasureOn            string  `json:"measureOn"`
	Status               string  `json:"status"`
	MRRCents             *int64  `json:"mrrCents"`
	TrailingRevenueCents *int64  `json:"trailingRevenueCents"`
	Achieved             *bool   `json:"achieved"`
	PaymentCents         *int64  `json:"paymentCents"`
	BuyerConfirmedAt     *string `json:"buyerConfirmedAt"`
	SellerConfirmedAt    *string `json:"sellerConfirmedAt"`
	PaidAt               *string `json:"paidAt"`
}

// TransitionPlan is the structured post-close support (epic 28.4).
type TransitionPlan struct {
	HoursPerWeek  float64  `json:"hoursPerWeek"`
	DurationWeeks int      `json:"durationWeeks"`
	Channels      []string `json:"channels"`
	Tasks         []string `json:"tasks"`
	HoursAgreed   float64  `json:"hoursAgreed"`
	HoursUsed     float64  `json:"hoursUsed"`   // confirmed by the buyer
	HoursLogged   float64  `json:"hoursLogged"` // logged by the seller, confirmed or not
}

// SupportSession is one logged support session.
type SupportSession struct {
	ID               string  `json:"id"`
	Hours            float64 `json:"hours"`
	SessionOn        string  `json:"sessionOn"`
	Notes            string  `json:"notes"`
	BuyerConfirmedAt *string `json:"buyerConfirmedAt"`
}
