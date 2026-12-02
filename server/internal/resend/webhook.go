// Package resend verifies and reads Resend bounce and complaint webhooks.
// Product Exit sends mail over SMTP. When that SMTP is Resend, Resend posts
// Svix-signed JSON to /api/v1/webhooks/resend. Soft bounces are ignored.
package resend

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Reasons stored for a suppression. Soft bounces have none.
const (
	ReasonHardBounce = "hard_bounce"
	ReasonComplaint  = "complaint"
	Provider         = "resend"
)

// Signature tolerance. Older deliveries are refused so a captured body cannot
// be replayed after the window.
const SignatureTolerance = 5 * time.Minute

// Headers are the Svix headers Resend sends. Webhook-* is the unprefixed alias.
type Headers struct {
	ID        string
	Timestamp string
	Signature string
}

// Event is a hard bounce or a complaint, with the addresses to suppress.
// A delivery Resend should not retry and that changes nothing has Ignore set.
type Event struct {
	Ignore  bool
	Reason  string
	Emails  []string
	Summary string
}

// Verify checks a Svix signature. An empty secret is accepted only when
// allowUnsigned is set (development). A configured secret is always checked.
func Verify(secret string, h Headers, body []byte, allowUnsigned bool, now time.Time) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		if allowUnsigned {
			return nil
		}
		return errNoSecret
	}
	key, err := secretKey(secret)
	if err != nil {
		return errBadSignature
	}
	if h.ID == "" || h.Timestamp == "" || h.Signature == "" {
		return errBadSignature
	}
	sec, err := strconv.ParseInt(h.Timestamp, 10, 64)
	if err != nil {
		return errBadSignature
	}
	age := now.Sub(time.Unix(sec, 0))
	if age < 0 {
		age = -age
	}
	if age > SignatureTolerance {
		return errStale
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(h.ID + "." + h.Timestamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	matched := false
	for _, part := range strings.Fields(h.Signature) {
		ver, sig, ok := strings.Cut(part, ",")
		if !ok || ver != "v1" {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(sig)
		if err != nil {
			continue
		}
		if hmac.Equal(got, want) {
			matched = true
		}
	}
	if !matched {
		return errBadSignature
	}
	return nil
}

func secretKey(secret string) ([]byte, error) {
	secret = strings.TrimPrefix(secret, "whsec_")
	key, err := base64.StdEncoding.DecodeString(secret)
	if err != nil || len(key) == 0 {
		return nil, errBadSignature
	}
	return key, nil
}

// Sentinel errors. The HTTP layer maps them; they carry no request data.
var (
	errNoSecret     = &verifyError{"webhook secret is not configured"}
	errBadSignature = &verifyError{"invalid signature"}
	errStale        = &verifyError{"timestamp is too old"}
	errBadBody      = &verifyError{"invalid body"}
)

type verifyError struct{ msg string }

func (e *verifyError) Error() string { return "resend webhook: " + e.msg }

// NotConfigured reports a missing secret outside development.
func NotConfigured(err error) bool { return errors.Is(err, errNoSecret) }

// BadSignature reports a signature or secret that did not verify.
func BadSignature(err error) bool { return errors.Is(err, errBadSignature) }

// Stale reports a timestamp outside SignatureTolerance.
func Stale(err error) bool { return errors.Is(err, errStale) }

// BadBody reports JSON that is not a Resend event.
func BadBody(err error) bool { return errors.Is(err, errBadBody) }

type payload struct {
	Type string `json:"type"`
	Data struct {
		To     flexibleStrings `json:"to"`
		Email  string          `json:"email"`
		Bounce struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"bounce"`
	} `json:"data"`
}

// flexibleStrings accepts a string or an array. Resend sends an array.
type flexibleStrings []string

func (s *flexibleStrings) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var one string
		if err := json.Unmarshal(b, &one); err != nil {
			return err
		}
		*s = []string{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*s = many
	return nil
}

// Parse reads a Resend event. Ignore is set for anything that is not a hard
// bounce or a complaint, including soft (transient) bounces.
func Parse(body []byte) (Event, error) {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return Event{}, errBadBody
	}
	ev := Event{Emails: addresses(append(p.Data.To, p.Data.Email))}
	switch p.Type {
	case "email.complained":
		ev.Reason = ReasonComplaint
		ev.Summary = ReasonComplaint
	case "email.bounced":
		if !hardBounce(p.Data.Bounce.Type) {
			ev.Ignore = true
			return ev, nil
		}
		ev.Reason = ReasonHardBounce
		ev.Summary = summary(ReasonHardBounce, p.Data.Bounce.Message)
	default:
		ev.Ignore = true
	}
	if ev.Reason != "" && len(ev.Emails) == 0 {
		// Nothing to suppress. Acknowledge so Resend does not retry.
		ev.Ignore = true
	}
	return ev, nil
}

func hardBounce(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "permanent", "hardbounce", "hard_bounce", "hard":
		return true
	default:
		return false
	}
}

func addresses(raw []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		addr, err := mail.ParseAddress(item)
		if err != nil {
			continue
		}
		email := strings.ToLower(addr.Address)
		if !strings.Contains(email, "@") || len(email) > 254 || seen[email] {
			continue
		}
		seen[email] = true
		out = append(out, email)
	}
	return out
}

var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)

func summary(reason, message string) string {
	message = emailPattern.ReplaceAllString(message, "[redacted]")
	message = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(message))
	if message == "" {
		return reason
	}
	text := reason + ": " + message
	if utf8.RuneCountInString(text) > 300 {
		text = string([]rune(text)[:300])
	}
	return text
}
