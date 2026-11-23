package checkr

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Event is the part of a Checkr webhook we act on. Report contents are ignored.
type Event struct {
	Type         string
	CandidateID  string
	InvitationID string
	ReportID     string
	Result       string // "clear", "consider", or empty
	ObjectStatus string
}

// ValidSignature reports whether header is the hex HMAC-SHA256 of body keyed
// with the partner client secret.
func ValidSignature(secret, header string, body []byte) bool {
	if secret == "" || strings.TrimSpace(header) == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	got, err := hex.DecodeString(strings.TrimSpace(header))
	if err != nil || len(got) != len(expected) {
		return false
	}
	return hmac.Equal(got, expected)
}

// ParseEvent reads a webhook body. Unknown fields, including anything Checkr
// attaches about the person, are discarded.
func ParseEvent(body []byte) (Event, error) {
	var raw struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID          string  `json:"id"`
				Status      string  `json:"status"`
				Result      string  `json:"result"`
				CandidateID string  `json:"candidate_id"`
				ReportID    *string `json:"report_id"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Event{}, err
	}
	ev := Event{
		Type:         raw.Type,
		CandidateID:  raw.Data.Object.CandidateID,
		ObjectStatus: raw.Data.Object.Status,
		Result:       reportOutcome(raw.Data.Object.Status, raw.Data.Object.Result),
	}
	switch {
	case strings.HasPrefix(raw.Type, "report."):
		ev.ReportID = raw.Data.Object.ID
	case strings.HasPrefix(raw.Type, "invitation."):
		ev.InvitationID = raw.Data.Object.ID
		if raw.Data.Object.ReportID != nil {
			ev.ReportID = *raw.Data.Object.ReportID
		}
	}
	return ev, nil
}

func reportOutcome(status, result string) string {
	for _, v := range []string{result, status} {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "clear", "consider":
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return ""
}

// NextStatus maps a webhook onto our background-check status. changed is
// false when the stored status should stay as it is. A clear result is the
// only one that earns the public green check.
func NextStatus(current string, ev Event) (next string, changed bool) {
	switch ev.Type {
	case "invitation.expired":
		if current == "pending" {
			return "expired", true
		}
	case "invitation.cancelled", "invitation.deleted":
		if current == "pending" {
			return "canceled", true
		}
	case "invitation.completed", "report.created", "report.resumed":
		if current == "clear" || current == "consider" || current == "pending" {
			return current, false
		}
		return "pending", true
	case "report.suspended":
		if current == "clear" || current == "consider" || current == "suspended" {
			return current, false
		}
		return "suspended", true
	case "report.disputed":
		if current == "pending" {
			return current, false
		}
		return "pending", true
	case "report.completed":
		switch ev.Result {
		case "clear":
			if current != "clear" {
				return "clear", true
			}
		case "consider":
			if current != "consider" {
				return "consider", true
			}
		}
	}
	return current, false
}
