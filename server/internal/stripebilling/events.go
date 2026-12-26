package stripebilling

import (
	"encoding/json"
	"time"
)

// Event is a webhook envelope. Object is the event's data.object, decoded by
// the typed helpers below.
type Event struct {
	ID     string
	Type   string
	Object json.RawMessage
}

// ParseEvent reads a webhook body.
func ParseEvent(body []byte) (Event, error) {
	var raw struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Event{}, err
	}
	return Event{ID: raw.ID, Type: raw.Type, Object: raw.Data.Object}, nil
}

// Session decodes a checkout.session object.
func (e Event) Session() (CheckoutSession, error) {
	var s CheckoutSession
	err := json.Unmarshal(e.Object, &s)
	return s, err
}

// Subscription is the part of a subscription we use. Newer API versions put
// the period on the items, older ones on the subscription.
type Subscription struct {
	ID                string            `json:"id"`
	Status            string            `json:"status"`
	CancelAtPeriodEnd bool              `json:"cancel_at_period_end"`
	CurrentPeriodEnd  int64             `json:"current_period_end"`
	Metadata          map[string]string `json:"metadata"`
	Items             struct {
		Data []struct {
			CurrentPeriodEnd int64 `json:"current_period_end"`
		} `json:"data"`
	} `json:"items"`
}

// PeriodEnd is when the paid-for period ends, or the zero time if unknown.
func (s Subscription) PeriodEnd() time.Time {
	end := s.CurrentPeriodEnd
	for _, it := range s.Items.Data {
		if it.CurrentPeriodEnd > end {
			end = it.CurrentPeriodEnd
		}
	}
	if end == 0 {
		return time.Time{}
	}
	return time.Unix(end, 0).UTC()
}

// Subscription decodes a customer.subscription object.
func (e Event) Subscription() (Subscription, error) {
	var s Subscription
	err := json.Unmarshal(e.Object, &s)
	return s, err
}

// Invoice is the part of an invoice we use.
type Invoice struct {
	ID            string `json:"id"`
	BillingReason string `json:"billing_reason"`
	AmountPaid    int64  `json:"amount_paid"`
	Currency      string `json:"currency"`
	PaymentIntent string `json:"payment_intent"`
	Subscription  string `json:"subscription"`
	Parent        struct {
		SubscriptionDetails struct {
			Subscription string `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
	Lines struct {
		Data []struct {
			Period struct {
				End int64 `json:"end"`
			} `json:"period"`
		} `json:"data"`
	} `json:"lines"`
}

// SubscriptionID is the subscription the invoice bills, under either API shape.
func (i Invoice) SubscriptionID() string {
	if i.Subscription != "" {
		return i.Subscription
	}
	return i.Parent.SubscriptionDetails.Subscription
}

// PeriodEnd is the end of the period the invoice paid for.
func (i Invoice) PeriodEnd() time.Time {
	var end int64
	for _, l := range i.Lines.Data {
		if l.Period.End > end {
			end = l.Period.End
		}
	}
	if end == 0 {
		return time.Time{}
	}
	return time.Unix(end, 0).UTC()
}

// Invoice decodes an invoice object.
func (e Event) Invoice() (Invoice, error) {
	var i Invoice
	err := json.Unmarshal(e.Object, &i)
	return i, err
}

// Charge is the part of a charge we use.
type Charge struct {
	ID             string `json:"id"`
	PaymentIntent  string `json:"payment_intent"`
	Amount         int64  `json:"amount"`
	AmountRefunded int64  `json:"amount_refunded"`
	Refunded       bool   `json:"refunded"`
}

// Charge decodes a charge object.
func (e Event) Charge() (Charge, error) {
	var c Charge
	err := json.Unmarshal(e.Object, &c)
	return c, err
}

// Dispute is a cardholder's request to their bank for a charge back.
type Dispute struct {
	ID            string `json:"id"`
	PaymentIntent string `json:"payment_intent"`
	Amount        int64  `json:"amount"`
	Reason        string `json:"reason"`
	// Status is won, lost, needs_response or under_review, or the same with a
	// warning_ prefix for an inquiry that has not taken any money.
	Status string `json:"status"`
}

// Dispute decodes a dispute object.
func (e Event) Dispute() (Dispute, error) {
	var d Dispute
	err := json.Unmarshal(e.Object, &d)
	return d, err
}
