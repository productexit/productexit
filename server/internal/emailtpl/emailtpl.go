// Package emailtpl defines the emails Sellbility sends and renders them. The
// defaults live here; an admin can override a subject and body in the portal.
package emailtpl

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/sellbility/sellbility/server/internal/apierr"
)

// Template keys.
const (
	AccountSuspended  = "account_suspended"
	AccountReinstated = "account_reinstated"
	Outbid            = "outbid"
	NDASignedCopy     = "nda_signed_copy"
	NDANewSignature   = "nda_new_signature"
	NDAApproved       = "nda_approved"
)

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
}

const (
	MaxSubjectLen = 200
	MaxBodyLen    = 10000
)

var defs = []Def{
	{
		Key:         AccountSuspended,
		Name:        "Account suspended",
		Description: "Sent to a person when an admin suspends their account. The reason is the one the admin typed.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
			{"Reason", "The reason the admin gave", "Repeated reports of misleading revenue figures on a listing."},
		},
		Subject: "Your Sellbility account has been suspended",
		Body: `Hi {{.Name}},

Your Sellbility account ({{.Email}}) has been suspended.

Reason:
{{.Reason}}

While your account is suspended you can't sign in or use the marketplace. If you think this is a mistake, reply to this email and we'll take another look.

The Sellbility team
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
		Subject: "Your Sellbility account is active again",
		Body: `Hi {{.Name}},

The suspension on your Sellbility account ({{.Email}}) has been lifted. You can sign in again.

The Sellbility team
`,
	},
	{
		Key:         Outbid,
		Name:        "Outbid on a listing",
		Description: "Sent to a bidder when someone else places a higher bid on an auction they were winning. Skipped if they turned off bid notifications.",
		Variables: []Variable{
			{"Name", "The outbid bidder's display name", "Alex Rivera"},
			{"Listing", "The name of the listing", "Acme Analytics"},
			{"NewBid", "The new highest bid, formatted as dollars", "$12,500"},
			{"YourBid", "The bidder's own previous bid, formatted as dollars", "$12,000"},
			{"URL", "Link to the listing", "https://sellbility.example/listings/123"},
		},
		Subject: "You've been outbid on {{.Listing}}",
		Body: `Hi {{.Name}},

Someone has outbid you on {{.Listing}}.

New highest bid: {{.NewBid}}
Your bid: {{.YourBid}}

Place a higher bid to get back in the lead:
{{.URL}}

The Sellbility team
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
			{"URL", "Link to the listing", "https://sellbility.example/listings/123"},
		},
		Subject: "Your signed NDA for {{.Listing}}",
		Body: `Hi {{.Name}},

You signed the non-disclosure agreement for {{.Listing}} on {{.SignedAt}}, as "{{.SignedName}}". Keep this email as your copy.

{{.Seller}} will review your request. You'll get another email when they share the confidential details.

{{.URL}}

----------------------------------------------------------------------

{{.Agreement}}

The Sellbility team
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
			{"URL", "Link to the NDA review page in Studio", "https://sellbility.example/studio/ndas"},
		},
		Subject: "{{.Signer}} signed the NDA for {{.Listing}}",
		Body: `Hi {{.Name}},

{{.Signer}} signed the NDA for {{.Listing}}. Review their profile and decide whether to share the confidential details:

{{.URL}}

The Sellbility team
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
			{"URL", "Link to the listing", "https://sellbility.example/listings/123"},
		},
		Subject: "{{.Seller}} shared the details of {{.Listing}}",
		Body: `Hi {{.Name}},

{{.Seller}} approved your NDA. The confidential details of {{.Listing}} are now visible to you:

{{.URL}}

Remember that the NDA you signed covers everything you see.

The Sellbility team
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
