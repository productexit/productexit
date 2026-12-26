package escrowcom

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Transaction is the part of an Escrow.com transaction we read. Escrow.com
// has no overall status field: the state is read from each party's agreed
// flag and each item's schedule and status.
type Transaction struct {
	ID          int64   `json:"id"`
	Reference   string  `json:"reference"`
	Currency    string  `json:"currency"`
	IsCancelled bool    `json:"is_cancelled"`
	Parties     []Party `json:"parties"`
	Items       []Item  `json:"items"`
}

// IDString is the transaction id as stored in escrow_transactions.provider_ref.
func (t Transaction) IDString() string { return strconv.FormatInt(t.ID, 10) }

// Party is a buyer, seller, broker or partner.
type Party struct {
	Customer string `json:"customer"`
	Role     string `json:"role"`
	Agreed   bool   `json:"agreed"`
}

// Item is a line in the transaction: the asset being sold or a fee.
type Item struct {
	ID       int64      `json:"id"`
	Type     string     `json:"type"`
	Status   ItemStatus `json:"status"`
	Schedule []Schedule `json:"schedule"`
}

// ItemStatus is the delivery state of an item.
type ItemStatus struct {
	Shipped   bool `json:"shipped"`
	Received  bool `json:"received"`
	Accepted  bool `json:"accepted"`
	Rejected  bool `json:"rejected"`
	Canceled  bool `json:"canceled"`
	InDispute bool `json:"in_dispute"`
}

// Schedule is one payment: payer, beneficiary, and where the money is.
type Schedule struct {
	Amount              Cents          `json:"amount"`
	PayerCustomer       string         `json:"payer_customer"`
	BeneficiaryCustomer string         `json:"beneficiary_customer"`
	Status              ScheduleStatus `json:"status"`
}

// ScheduleStatus says whether a payment is secured, paid out or refunded.
type ScheduleStatus struct {
	Secured                bool `json:"secured"`
	DisbursedToBeneficiary bool `json:"disbursed_to_beneficiary"`
	DisbursedToPayer       bool `json:"disbursed_to_payer"`
}

// State is a transaction reduced to what the deal room needs.
type State struct {
	BuyerAgreed  bool
	SellerAgreed bool
	Cancelled    bool
	// Funded means every payment for the asset is secured with Escrow.com.
	Funded bool
	// Released means the asset payments went to the seller: the buyer
	// accepted, or the inspection period lapsed.
	Released bool
	// Refunded means an asset payment went back to the buyer.
	Refunded  bool
	Shipped   bool
	Received  bool
	Rejected  bool
	InDispute bool
	// AmountCents is the total the buyer pays for the asset, before fees.
	AmountCents int64
	// PartiesMatch is false when the buyer or seller on Escrow.com is not the
	// account the deal expects (Escrow.com lets parties be modified).
	PartiesMatch bool
	// Currency is Escrow.com's code for it, in lower case.
	Currency string
	// BrokerFeeCents is Product Exit's success fee as it stands on Escrow.com,
	// and BrokerFeeFromSeller is false when anyone but the seller pays it.
	BrokerFeeCents      int64
	BrokerFeeFromSeller bool
}

// CurrencyIs reports whether the transaction is in an ISO currency.
func (s State) CurrencyIs(iso string) bool {
	want, ok := Currency(iso)
	return ok && s.Currency == want
}

// fee item types are not the asset being sold.
func feeItem(kind string) bool {
	switch kind {
	case "broker_fee", "partner_fee", "shipping_fee":
		return true
	}
	return false
}

// sameAddress ignores case but, unlike strings.EqualFold, doesn't take ſ for s:
// money moves on this answer.
func sameAddress(a, b string) bool {
	return normalizeAddress(a) == normalizeAddress(b)
}

func normalizeAddress(a string) string { return strings.ToLower(strings.TrimSpace(a)) }

// State reads the transaction for the expected buyer and seller.
func (t Transaction) State(buyerEmail, sellerEmail string) State {
	s := State{Cancelled: t.IsCancelled, Currency: strings.ToLower(strings.TrimSpace(t.Currency)), BrokerFeeFromSeller: true}
	var buyerOK, sellerOK bool
	for _, p := range t.Parties {
		switch p.Role {
		case "buyer":
			s.BuyerAgreed = p.Agreed
			buyerOK = sameAddress(p.Customer, buyerEmail)
		case "seller":
			s.SellerAgreed = p.Agreed
			sellerOK = sameAddress(p.Customer, sellerEmail)
		}
	}
	s.PartiesMatch = buyerOK && sellerOK

	schedules, secured, disbursed := 0, 0, 0
	assets := 0
	s.Shipped, s.Received = true, true
	for _, it := range t.Items {
		if it.Type == "broker_fee" {
			for _, sc := range it.Schedule {
				// A "broker fee" paid to one of the parties is not ours.
				if sameAddress(sc.BeneficiaryCustomer, buyerEmail) || sameAddress(sc.BeneficiaryCustomer, sellerEmail) {
					continue
				}
				s.BrokerFeeCents += int64(sc.Amount)
				if sc.PayerCustomer != "" && !sameAddress(sc.PayerCustomer, sellerEmail) {
					s.BrokerFeeFromSeller = false
				}
			}
		}
		if feeItem(it.Type) {
			continue
		}
		assets++
		s.Shipped = s.Shipped && it.Status.Shipped
		s.Received = s.Received && it.Status.Received
		s.Rejected = s.Rejected || it.Status.Rejected
		s.InDispute = s.InDispute || it.Status.InDispute
		s.Cancelled = s.Cancelled || it.Status.Canceled
		for _, sc := range it.Schedule {
			schedules++
			s.AmountCents += int64(sc.Amount)
			if sc.Status.Secured {
				secured++
			}
			if sc.Status.DisbursedToBeneficiary {
				disbursed++
			}
			if sc.Status.DisbursedToPayer {
				s.Refunded = true
			}
		}
	}
	if assets == 0 {
		s.Shipped, s.Received = false, false
	}
	s.Funded = schedules > 0 && secured == schedules
	s.Released = schedules > 0 && disbursed == schedules
	if s.Released {
		s.Funded = true // the money passed through escrow even if secured is no longer reported
	}
	return s
}

// WebhookTransactionID finds a transaction id in a webhook body. Escrow.com
// does not document the payload, so it looks for "transaction_id" anywhere,
// or the "id" of a "transaction" object. ok is false when there is none; the
// caller then syncs every open transaction instead. The body is only a hint:
// the state always comes from fetching the transaction.
func WebhookTransactionID(body []byte) (id string, ok bool) {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return "", false
	}
	return findID(v, 0)
}

func findID(v any, depth int) (string, bool) {
	if depth > 4 {
		return "", false
	}
	obj, isObj := v.(map[string]any)
	if !isObj {
		return "", false
	}
	if id, ok := idValue(obj["transaction_id"]); ok {
		return id, true
	}
	if tx, isTx := obj["transaction"].(map[string]any); isTx {
		if id, ok := idValue(tx["id"]); ok {
			return id, true
		}
	}
	for _, child := range obj {
		if id, ok := findID(child, depth+1); ok {
			return id, true
		}
	}
	return "", false
}

func idValue(v any) (string, bool) {
	switch x := v.(type) {
	case float64:
		if x > 0 && x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10), true
		}
	case string:
		if n, err := strconv.ParseInt(x, 10, 64); err == nil && n > 0 {
			return x, true
		}
	}
	return "", false
}
