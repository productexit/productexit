// Package emailtpl defines the emails Product Exit sends and renders them. The
// defaults live here; an admin can override a subject and body in the portal.
package emailtpl

import (
	"bytes"
	"fmt"
	"maps"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"github.com/productexit/productexit/server/internal/apierr"
)

// Template keys.
const (
	AccountSuspended         = "account_suspended"
	AccountReinstated        = "account_reinstated"
	Outbid                   = "outbid"
	NDASignedCopy            = "nda_signed_copy"
	NDANewSignature          = "nda_new_signature"
	NDAApproved              = "nda_approved"
	DDQuestionAsked          = "dd_question_asked"
	DDQuestionAnswered       = "dd_question_answered"
	DDQuestionClosed         = "dd_question_closed"
	PasswordReset            = "password_reset"
	PasswordChanged          = "password_changed"
	VerifyEmail              = "verify_email"
	EmailChanged             = "email_changed"
	LoginLocked              = "login_locked"
	MFAEnabled               = "mfa_enabled"
	MFADisabled              = "mfa_disabled"
	MFAReset                 = "mfa_reset"
	MFAResetRequested        = "mfa_reset_requested"
	AccountDeletionScheduled = "account_deletion_scheduled"
	AccountDeleted           = "account_deleted"
	DataExportRequested      = "data_export_requested"
	AdminSecurityAlert       = "admin_security_alert"
	DataExportReady          = "data_export_ready"
	DDReviewDelivered        = "dd_review_delivered"
	DealInstallmentDue       = "deal_installment_due"
	DealEarnoutMeasured      = "deal_earnout_measured"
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
	// CategoryDigest is the weekly digest of an account holder.
	CategoryDigest = "digest"
	// CategoryNewsletter is the digest of a subscriber without an account.
	CategoryNewsletter = "newsletter"
	// CategoryInvitations is sellers' invitations to look at a listing.
	CategoryInvitations = "invitations"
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
	case CategoryDigest, CategoryNewsletter:
		return "weekly digest"
	case CategoryInvitations:
		return "listing invitation"
	case CategoryReports:
		return "listing report and reminder"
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
	// Blocks is the built-in layout. Nil means it follows from Body.
	Blocks []Block
	// Category is the preference this email respects. Empty for account and
	// security emails, which aren't optional.
	Category string
	// Always sends the email whatever the preference says: it needs the
	// recipient to act, or reports something they must know.
	Always bool
	// Optional names placeholders that queued emails may lack, because they
	// were added after those emails were queued, or that are often empty.
	Optional []string
}

// Fill returns data with every missing optional placeholder set to "".
func (d Def) Fill(data map[string]string) map[string]string {
	out := maps.Clone(data)
	if out == nil {
		out = map[string]string{}
	}
	for _, k := range d.Optional {
		if _, ok := out[k]; !ok {
			out[k] = ""
		}
	}
	return out
}

// The phone apps' store pages. The website has the same addresses in
// features/app/app-download.tsx.
const (
	AppStoreURL   = "https://apps.apple.com/app/id6850508304"
	GooglePlayURL = "https://play.google.com/store/apps/details?id=com.productexit.app"
)

const (
	MaxSubjectLen = 200
	MaxBodyLen    = 10000
)

var defs = []Def{
	{
		Key:         VerifyEmail,
		Name:        "Confirm your email",
		Description: "Sent after signup, when someone resends it, and when they change their email. The link works once, and only for a session of that account.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"URL", "The one-time link that confirms the address", "https://productexit.example/verify-email?token=abc123"},
			{"Hours", "How many hours the link stays valid", "48"},
		},
		Subject: "Confirm your Product Exit email",
		Body: `Hi {{.Name}},

Confirm your email address to make offers, bid, message sellers and sign NDAs on Product Exit. Sign in to this account first, then open the link. It works for {{.Hours}} hours and does nothing while you are signed out or signed in as someone else:

{{.URL}}

If you didn't create a Product Exit account, you can ignore this email. Do not sign in to an account you didn't create.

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
		Key:         MFAEnabled,
		Name:        "Two-factor turned on",
		Description: "Sent when two-factor authentication is switched on, so the owner notices if it wasn't them.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "Two-factor authentication is on for your Product Exit account",
		Body: `Hi {{.Name}},

Two-factor authentication is now on for your Product Exit account ({{.Email}}). You'll need a code from your authenticator app, or a recovery code, to sign in.

If this wasn't you, change your password right away and contact support.

The Product Exit team
`,
	},
	{
		Key:         MFADisabled,
		Name:        "Two-factor turned off",
		Description: "Sent when two-factor authentication is switched off.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "Two-factor authentication was turned off",
		Body: `Hi {{.Name}},

Two-factor authentication was turned off for your Product Exit account ({{.Email}}).

If this wasn't you, change your password right away and contact support.

The Product Exit team
`,
	},
	{
		Key:         MFAReset,
		Name:        "Two-factor reset by support",
		Description: "Sent when support resets two-factor after re-verifying the owner's identity.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "Two-factor authentication was reset on your account",
		Body: `Hi {{.Name}},

Our support team reset two-factor authentication on your Product Exit account ({{.Email}}) after confirming your identity. Sign in with your password and turn it on again from Security settings.

If you didn't ask for this, change your password and contact support right away.

The Product Exit team
`,
	},
	{
		Key:         AccountDeletionScheduled,
		Name:        "Account deletion scheduled",
		Description: "Sent when someone asks to delete their account. The account is removed on the date shown unless they log in first.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
			{"Date", "The day the account will be deleted", "8 December 2026"},
		},
		Subject: "Your Product Exit account is scheduled for deletion",
		Body: `Hi {{.Name}},

We received a request to delete the Product Exit account for {{.Email}}. It will be deleted on {{.Date}}.

To keep your account, log in before then and the deletion is cancelled. Records we must keep for legal and financial reasons, such as completed deals and signed agreements, stay on file, with your personal details removed where the law allows.

If you didn't ask for this, log in and change your password.

The Product Exit team
`,
	},
	{
		Key:         AccountDeleted,
		Name:        "Account deleted",
		Description: "Sent once an account has been anonymised. It goes to the address the account had.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The address the account had", "alex@example.com"},
		},
		Subject: "Your Product Exit account has been deleted",
		Body: `Hi {{.Name}},

Your Product Exit account ({{.Email}}) has been deleted. Your personal details have been removed. Records we must keep, such as completed deals and signed agreements, are held for seven years as the law requires.

The Product Exit team
`,
	},
	{
		Key:         AdminSecurityAlert,
		Name:        "Admin security alert",
		Description: "Sent to every admin when integration settings or a staff role change.",
		Variables: []Variable{
			{"Name", "The admin's display name", "Alex Rivera"},
			{"Actor", "Who made the change", "Sam Lee (sam@example.com)"},
			{"Change", "What they did", "changed the role of kim@example.com from user to admin"},
		},
		Subject: "Admin change on Product Exit",
		Body: `Hi {{.Name}},

{{.Actor}} {{.Change}}.

If you don't recognise this, act now: sign in, check the audit log, remove that person's admin role, and replace the affected credentials.

The Product Exit team
`,
	},
	{
		Key:         DataExportRequested,
		Name:        "Data export requested",
		Description: "Sent as soon as someone asks for a copy of their data, so the owner notices if it wasn't them.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "A copy of your Product Exit data was requested",
		Body: `Hi {{.Name}},

Someone signed in to your Product Exit account ({{.Email}}) asked for a copy of all its data. We'll email you when it's ready.

If this wasn't you, change your password right away, which signs out every other device, and contact support.

The Product Exit team
`,
	},
	{
		Key:         DataExportReady,
		Name:        "Data export ready",
		Description: "Sent when a requested copy of someone's data is ready to download. The link expires after seven days.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
			{"Link", "Where to download the export when signed in", "https://productexit.example/account/data?export=0b1c"},
		},
		Subject: "Your Product Exit data export is ready",
		Body: `Hi {{.Name}},

Your copy of the data we hold for {{.Email}} is ready. Sign in and download it here:

{{.Link}}

The link works for seven days. If you didn't ask for this, sign in and contact support.

The Product Exit team
`,
	},
	{
		Key:         DDReviewDelivered,
		Name:        "Assisted review delivered",
		Description: "Sent to the buyer when a Product Exit reviewer has delivered the due-diligence review.",
		Variables: []Variable{
			{"Name", "The buyer's display name", "Alex Rivera"},
			{"Email", "The buyer's email address", "alex@example.com"},
		},
		Subject: "Your assisted due diligence review is ready",
		Body: `Hi {{.Name}},

The Product Exit reviewer has finished the due diligence review for your deal. Open the deal room to read it. The report is also available to you there.

The Product Exit team
`,
	},
	{
		Key:         DealInstallmentDue,
		Name:        "Seller note payment due",
		Description: "Sent to both parties three days before a seller-note payment falls due, so each can confirm it when paid.",
		Variables: []Variable{
			{"Name", "The recipient's display name", "Alex Rivera"},
			{"Email", "The recipient's email address", "alex@example.com"},
			{"Reference", "The deal reference", "SLB-2001"},
			{"Amount", "The payment amount", "$4,210.00"},
			{"DueOn", "The due date", "8 December 2026"},
		},
		Subject: "Seller note payment due on {{.DueOn}}",
		Body: `Hi {{.Name}},

A payment of {{.Amount}} on deal {{.Reference}} falls due on {{.DueOn}}. Product Exit doesn't collect it. Make the payment directly, then both of you confirm it in the deal room.

The Product Exit team
`,
	},
	{
		Key:         DealEarnoutMeasured,
		Name:        "Earnout measured",
		Description: "Sent to both parties when an earnout measurement is in, with the payment it produced. Both confirm the payment in the deal room.",
		Variables: []Variable{
			{"Name", "The recipient's display name", "Alex Rivera"},
			{"Email", "The recipient's email address", "alex@example.com"},
			{"Reference", "The deal reference", "SLB-2001"},
			{"Amount", "The payment the measurement produced", "$12,500.00"},
			{"Date", "The measurement date", "8 December 2026"},
		},
		Subject: "Earnout measured on deal {{.Reference}}",
		Body: `Hi {{.Name}},

The earnout on deal {{.Reference}} was measured on {{.Date}}. The payment it produced is {{.Amount}}. Open the deal room to confirm it. Product Exit doesn't move the money.

The Product Exit team
`,
	},
	{
		Key:         MFAResetRequested,
		Name:        "Two-factor reset requested",
		Description: "Sent when support has asked for two-factor to be reset. The reset completes once the owner verifies their identity again.",
		Variables: []Variable{
			{"Name", "The person's display name", "Alex Rivera"},
			{"Email", "The account's email address", "alex@example.com"},
		},
		Subject: "Verify your identity to finish a two-factor reset",
		Body: `Hi {{.Name}},

Our support team has asked for two-factor authentication to be reset on your Product Exit account ({{.Email}}). To finish it:

1. Log in on the Product Exit website with your email and password.
2. When it asks for a code, choose "Verify your identity instead".

Your two-factor stays on until that check is done. If you're already logged in, you can also start the check from your profile.

If you didn't expect this, contact support right away.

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
			{"NewBid", "The new highest bid, in the listing's currency", "$12,500"},
			{"YourBid", "The bidder's own previous bid, in the listing's currency", "$12,000"},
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
	data = plainNames(data)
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

// personKeys are the values that hold a person's name, which they typed themselves.
var personKeys = []string{"Name", "Buyer", "Seller", "Other", "Signer", "SignedName", "Owner", "Member"}

// plainNames keeps names on one line and free of links. New names are checked
// when they are saved; this covers the ones saved before that.
func plainNames(data map[string]string) map[string]string {
	out := maps.Clone(data)
	for _, k := range personKeys {
		if v, ok := out[k]; ok {
			out[k] = strings.ReplaceAll(strings.Join(strings.FieldsFunc(v, func(r rune) bool {
				return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
			}), " "), "://", " ")
		}
	}
	return out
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
