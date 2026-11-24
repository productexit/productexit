// Package emailtpl defines the emails Product Exit sends and renders them. The
// defaults live here; an admin can override a subject and body in the portal.
package emailtpl

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/productexit/productexit/server/internal/apierr"
)

// Template keys.
const (
	AccountSuspended   = "account_suspended"
	AccountReinstated  = "account_reinstated"
	Outbid             = "outbid"
	NDASignedCopy      = "nda_signed_copy"
	NDANewSignature    = "nda_new_signature"
	NDAApproved        = "nda_approved"
	DDQuestionAsked    = "dd_question_asked"
	DDQuestionAnswered = "dd_question_answered"
	DDQuestionClosed   = "dd_question_closed"
	PasswordReset      = "password_reset"
	PasswordChanged    = "password_changed"
	VerifyEmail        = "verify_email"
	EmailChanged       = "email_changed"
	LoginLocked        = "login_locked"
)

// Notification categories: the preference an email respects, and the group an
// unsubscribe link switches off.
const (
	CategoryOffers    = "offers"
	CategoryBids      = "bids"
	CategoryDeals     = "deals"
	CategoryMessages  = "messages"
	CategoryMarketing = "marketing"
	CategoryWatchlist = "watchlist"
	CategoryReports   = "reports"
)

// CategoryLabel is a category as it reads in an email footer.
func CategoryLabel(category string) string {
	switch category {
	case CategoryOffers:
		return "offer"
	case CategoryBids:
		return "bid"
	case CategoryDeals:
		return "deal"
	case CategoryMessages:
		return "message"
	case CategoryMarketing:
		return "product update"
	case CategoryWatchlist:
		return "watchlist and alert"
	case CategoryReports:
		return "weekly report"
	default:
		return ""
	}
}

// ValidCategory reports whether category is one a user can switch off.
func ValidCategory(category string) bool { return CategoryLabel(category) != "" }

// Variable is a placeholder an editor may use as {{.Name}}.
type Variable struct {
	Name   string
	Help   string
	Sample string
}

// Def is a built-in email.
type Def struct {
	Key         string
	Name        string
	Description string
	Variables   []Variable
	Subject     string
	Body        string
	// Category is the preference this email respects. Empty for account and
	// security emails, which aren't optional.
	Category string
	// Always sends the email whatever the preference says: it needs the
	// recipient to act, or reports something they must know.
	Always bool
}

const (
	MaxSubjectLen = 200
	MaxBodyLen    = 10000
)

var defs = []Def{
	{
		Key:         VerifyEmail,
		Name:        "Confirm your email",
		Description: "Sent after signup, when someone resends it, and when they change their email. The link works once.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"URL", "The one-time link that confirms the address", "https://productexit.example/verify-email?token=abc123"},
			{"Hours", "How many hours the link stays valid", "48"},
		},
		Subject: "Confirm your Product Exit email",
		Body: `Hi {{.Name}},

Confirm your email address to make offers, bid, message sellers and sign NDAs on Product Exit. This link works for {{.Hours}} hours:

{{.URL}}

If you didn't create a Product Exit account, you can ignore this email.

The Product Exit team
`,
	},
	{
		Key:         EmailChanged,
		Name:        "Email address changed",
		Description: "Sent to the old address when an account's email is changed, so the owner notices if it wasn't them.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The old email address", "alex@example.com"},
			{"NewEmail", "The new email address", "alex@new.example.com"},
		},
		Subject: "Your Product Exit email was changed",
		Body: `Hi {{.Name}},

The email for your Product Exit account was just changed from {{.Email}} to {{.NewEmail}}.

If this wasn't you, contact support right away.

The Product Exit team
`,
	},
	{
		Key:         LoginLocked,
		Name:        "Sign-in locked",
		Description: "Sent the first time in 24 hours that repeated failed sign-ins lock an account for a while.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Minutes", "How long sign-in stays locked", "15"},
		},
		Subject: "Sign-in to your Product Exit account is paused",
		Body: `Hi {{.Name}},

There were several failed attempts to sign in to your Product Exit account, so sign-in is paused for {{.Minutes}} minutes.

If that was you, wait and try again, or reset your password. If it wasn't, we suggest resetting your password now.

The Product Exit team
`,
	},
	{
		Key:         PasswordReset,
		Name:        "Password reset link",
		Description: "Sent when someone asks to reset a forgotten password. The link works once and expires.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"URL", "The one-time link to choose a new password", "https://productexit.example/reset-password?token=abc123"},
			{"Minutes", "How many minutes the link stays valid", "60"},
		},
		Subject: "Reset your Product Exit password",
		Body: `Hi {{.Name}},

Someone asked to reset the password for your Product Exit account. To choose a new one, open this link within {{.Minutes}} minutes:

{{.URL}}

If you didn't ask for this, you can ignore this email. Your password won't change.

The Product Exit team
`,
	},
	{
		Key:         PasswordChanged,
		Name:        "Password changed",
		Description: "Sent after a password is changed or reset, so the owner notices if it wasn't them.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "Your Product Exit password was changed",
		Body: `Hi {{.Name}},

The password for your Product Exit account ({{.Email}}) was just changed, and any other devices were signed out.

If this wasn't you, contact support right away.

The Product Exit team
`,
	},
	{
		Key:         AccountSuspended,
		Name:        "Account suspended",
		Description: "Sent to a person when an admin suspends their account. The reason is the one the admin typed.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
			{"Reason", "The reason the admin gave", "Repeated reports of misleading revenue figures on a listing."},
		},
		Subject: "Your Product Exit account has been suspended",
		Body: `Hi {{.Name}},

Your Product Exit account ({{.Email}}) has been suspended.

Reason:
{{.Reason}}

While your account is suspended you can't sign in or use the marketplace. If you think this is a mistake, reply to this email and we'll take another look.

The Product Exit team
`,
	},
	{
		Key:         AccountReinstated,
		Name:        "Account reinstated",
		Description: "Sent when an admin lifts a suspension.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "Your Product Exit account is active again",
		Body: `Hi {{.Name}},

The suspension on your Product Exit account ({{.Email}}) has been lifted. You can sign in again.

The Product Exit team
`,
	},
	{
		Key:         Outbid,
		Name:        "Outbid on a listing",
		Category:    CategoryBids,
		Description: "Sent to a bidder when someone else places a higher bid on an auction they were winning. Skipped if they turned off bid notifications.",
		Variables: []Variable{
			{"Name", "The outbid bidder's display name", "Alex Rivera"},
			{"Listing", "The name of the listing", "Acme Analytics"},
			{"NewBid", "The new highest bid, formatted as dollars", "$12,500"},
			{"YourBid", "The bidder's own previous bid, formatted as dollars", "$12,000"},
			{"URL", "Link to the listing", "https://productexit.example/listings/123"},
		},
		Subject: "You've been outbid on {{.Listing}}",
		Body: `Hi {{.Name}},

Someone has outbid you on {{.Listing}}.

New highest bid: {{.NewBid}}
Your bid: {{.YourBid}}

Place a higher bid to get back in the lead:
{{.URL}}

The Product Exit team
`,
	},
	{
		Key:         NDASignedCopy,
		Name:        "NDA signed (copy for the buyer)",
		Description: "Sent to a buyer right after they sign a listing's NDA, with the agreement as signed. A custom NDA is also attached as a PDF.",
		Variables: []Variable{
			{"Name", "The buyer's display name", "Alex Rivera"},
			{"Listing", "The listing's name, or \"Confidential listing\" while it is hidden", "Confidential listing"},
			{"Seller", "The seller's display name", "Priya Shah"},
			{"SignedName", "The full name the buyer typed to sign", "Alex J. Rivera"},
			{"SignedAt", "When they signed (UTC)", "Nov 23, 2026 at 14:05 UTC"},
			{"Agreement", "The full agreement text, or a note about the attached PDF", "MUTUAL NON-DISCLOSURE AGREEMENT …"},
			{"URL", "Link to the listing", "https://productexit.example/listings/123"},
		},
		Subject: "Your signed NDA for {{.Listing}}",
		Body: `Hi {{.Name}},

You signed the non-disclosure agreement for {{.Listing}} on {{.SignedAt}}, as "{{.SignedName}}". Keep this email as your copy.

{{.Seller}} will review your request. You'll get another email when they share the confidential details.

{{.URL}}

----------------------------------------------------------------------

{{.Agreement}}

The Product Exit team
`,
	},
	{
		Key:         NDANewSignature,
		Name:        "NDA signed (notice for the seller)",
		Description: "Sent to a seller when a buyer signs the NDA on one of their listings, so they can review the buyer and decide.",
		Variables: []Variable{
			{"Name", "The seller's display name", "Priya Shah"},
			{"Listing", "The listing's name", "Acme Analytics"},
			{"Signer", "The buyer's display name", "Alex Rivera"},
			{"URL", "Link to the NDA review page in Studio", "https://productexit.example/studio/ndas"},
		},
		Subject: "{{.Signer}} signed the NDA for {{.Listing}}",
		Body: `Hi {{.Name}},

{{.Signer}} signed the NDA for {{.Listing}}. Review their profile and decide whether to share the confidential details:

{{.URL}}

The Product Exit team
`,
	},
	{
		Key:         NDAApproved,
		Name:        "NDA approved",
		Description: "Sent to a buyer when the seller approves their NDA and the confidential details become visible.",
		Variables: []Variable{
			{"Name", "The buyer's display name", "Alex Rivera"},
			{"Listing", "The listing's name", "Acme Analytics"},
			{"Seller", "The seller's display name", "Priya Shah"},
			{"URL", "Link to the listing", "https://productexit.example/listings/123"},
		},
		Subject: "{{.Seller}} shared the details of {{.Listing}}",
		Body: `Hi {{.Name}},

{{.Seller}} approved your NDA. The confidential details of {{.Listing}} are now visible to you:

{{.URL}}

Remember that the NDA you signed covers everything you see.

The Product Exit team
`,
	},
}

// All returns the built-in templates in display order.
func All() []Def { return append([]Def(nil), defs...) }

// Lookup returns the built-in template for key.
func Lookup(key string) (Def, bool) {
	for _, d := range defs {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// Samples returns example values for a template's variables.
func (d Def) Samples() map[string]string {
	m := make(map[string]string, len(d.Variables))
	for _, v := range d.Variables {
		m[v.Name] = v.Sample
	}
	return m
}

func parse(name, text string) (*template.Template, error) {
	return template.New(name).Option("missingkey=error").Parse(text)
}

// Render fills subject and body with data. The subject is flattened to one line.
func Render(subject, body string, data map[string]string) (string, string, error) {
	s, err := execute("subject", subject, data)
	if err != nil {
		return "", "", err
	}
	b, err := execute("body", body, data)
	if err != nil {
		return "", "", err
	}
	s = strings.Join(strings.Fields(s), " ")
	return s, b, nil
}

func execute(name, text string, data map[string]string) (string, error) {
	t, err := parse(name, text)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Validate checks that an edited subject and body are usable: not empty, not
// too long, and only reference variables the email provides.
func (d Def) Validate(subject, body string) error {
	subject, body = strings.TrimSpace(subject), strings.TrimSpace(body)
	if subject == "" {
		return apierr.Validation("The subject can't be empty.")
	}
	if body == "" {
		return apierr.Validation("The body can't be empty.")
	}
	if utf8.RuneCountInString(subject) > MaxSubjectLen {
		return apierr.Validation(fmt.Sprintf("The subject must be %d characters or fewer.", MaxSubjectLen))
	}
	if utf8.RuneCountInString(body) > MaxBodyLen {
		return apierr.Validation(fmt.Sprintf("The body must be %d characters or fewer.", MaxBodyLen))
	}
	if _, _, err := Render(subject, body, d.Samples()); err != nil {
		return apierr.Validation(explain(err, d))
	}
	return nil
}

// explain turns a template error into advice an editor can act on.
func explain(err error, d Def) string {
	names := make([]string, 0, len(d.Variables))
	for _, v := range d.Variables {
		names = append(names, "{{."+v.Name+"}}")
	}
	msg := err.Error()
	if strings.Contains(msg, "map has no entry") || strings.Contains(msg, "can't evaluate") {
		return "That email uses a placeholder that doesn't exist. You can use: " + strings.Join(names, ", ") + "."
	}
	return "The template has a formatting error. Placeholders look like " + strings.Join(names, ", ") + "."
}
