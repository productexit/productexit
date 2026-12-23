package stripeidentity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// SignatureTolerance is how old a signed webhook may be, as Stripe's own
// libraries default to.
const SignatureTolerance = 5 * time.Minute

// EventVerified is sent when a check passes.
const EventVerified = "identity.verification_session.verified"

// Event is the part of a Stripe webhook we act on. Verified outputs (name,
// date of birth, ID number) are never read.
type Event struct {
	Type      string
	SessionID string
	Status    string
	LastError string
}

// ValidSignature checks a Stripe-Signature header ("t=...,v1=...") against
// the endpoint's signing secret, and rejects timestamps outside the tolerance.
func ValidSignature(secret, header string, body []byte, now time.Time) bool {
	if secret == "" || strings.TrimSpace(header) == "" {
		return false
	}
	var ts int64
	var sigs [][]byte
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return false
			}
			ts = n
		case "v1":
			if b, err := hex.DecodeString(value); err == nil {
				sigs = append(sigs, b)
			}
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return false
	}
	age := now.Sub(time.Unix(ts, 0))
	if age > SignatureTolerance || age < -SignatureTolerance {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(ts, 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	for _, sig := range sigs {
		if hmac.Equal(sig, expected) {
			return true
		}
	}
	return false
}

// ParseEvent reads a webhook body. Anything outside the session id, status,
// and error code is discarded.
func ParseEvent(body []byte) (Event, error) {
	var raw struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID        string `json:"id"`
				Object    string `json:"object"`
				Status    string `json:"status"`
				LastError *struct {
					Code string `json:"code"`
				} `json:"last_error"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Event{}, err
	}
	ev := Event{Type: raw.Type}
	if raw.Data.Object.Object == "identity.verification_session" {
		ev.SessionID = raw.Data.Object.ID
		ev.Status = raw.Data.Object.Status
		if raw.Data.Object.LastError != nil {
			ev.LastError = raw.Data.Object.LastError.Code
		}
	}
	return ev, nil
}

// KYC statuses, mirrored from models to keep this package free of app imports.
const (
	kycUnverified = "unverified"
	kycPending    = "pending"
	kycVerified   = "verified"
	kycRejected   = "rejected"
)

// NextKYC maps a webhook onto the user's kyc_status. changed is false when the
// stored status should stay. Verified is sticky: events can arrive out of
// order, and a verified session cannot go back.
func NextKYC(current string, ev Event) (next string, changed bool) {
	if current == kycVerified {
		return current, false
	}
	switch ev.Type {
	case "identity.verification_session.processing":
		next = kycPending
	case EventVerified:
		next = kycVerified
	case "identity.verification_session.requires_input":
		next = kycRejected
	case "identity.verification_session.canceled":
		next = kycUnverified
	default:
		return current, false
	}
	return next, next != current
}

// KYCForSession maps a retrieved session's status the same way, for when the
// user comes back before the webhook does.
func KYCForSession(current string, s Session) (next string, changed bool) {
	switch s.Status {
	case StatusProcessing:
		return NextKYC(current, Event{Type: "identity.verification_session.processing"})
	case StatusVerified:
		return NextKYC(current, Event{Type: EventVerified})
	case StatusCanceled:
		return NextKYC(current, Event{Type: "identity.verification_session.canceled"})
	case StatusRequiresInput:
		// A fresh session also requires input; only a failed check is a rejection.
		if s.LastError != "" {
			return NextKYC(current, Event{Type: "identity.verification_session.requires_input"})
		}
	}
	return current, false
}
