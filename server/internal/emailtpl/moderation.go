package emailtpl

// Listing moderation emails, sent to the seller.
const (
	ListingRemoved          = "listing_removed"
	ListingRestored         = "listing_restored"
	ListingApproved         = "listing_approved"
	ListingChangesRequested = "listing_changes_requested"
	ChannelReviewApproved   = "channel_review_approved"
	ChannelReviewDeclined   = "channel_review_declined"
	DealSupportMessage      = "deal_support_message"
	DealDisputeResolved     = "deal_dispute_resolved"
	TermsUpdated            = "terms_updated"
	OfferCountered          = "offer_countered"
	CounterAccepted         = "counter_accepted"
	CounterDeclined         = "counter_declined"
	OfferExpired            = "offer_expired"
)

func init() {
	defs = append(defs, []Def{
		{
			Key: ListingRemoved, Name: "Listing removed (seller)", Always: true,
			Description: "Sent to a seller when staff take their listing off the marketplace. The reason is the one the admin typed. Always sent.",
			Variables:   marketVars(Variable{"Reason", "The reason the admin gave", "The revenue figures could not be verified."}),
			Subject:     "Your listing {{.Listing}} was removed",
			Body: `Hi {{.Name}},

Product Exit removed your listing {{.Listing}} from the marketplace.

Reason:
{{.Reason}}

Open offers were declined. If you think this is a mistake, reply to this email.

{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ListingRestored, Name: "Listing restored (seller)", Always: true,
			Description: "Sent to a seller when staff restore a removed listing. It returns to draft, so they publish it again.",
			Variables:   marketVars(),
			Subject:     "Your listing {{.Listing}} was restored",
			Body: `Hi {{.Name}},

Product Exit restored {{.Listing}}. It is a draft again: review it and publish it when you're ready.

{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ListingApproved, Name: "Listing approved (seller)", Always: true,
			Description: "Sent to a seller when staff approve a listing that was waiting in the review queue. It goes live at once.",
			Variables:   marketVars(),
			Subject:     "{{.Listing}} is live",
			Body: `Hi {{.Name}},

We reviewed {{.Listing}} and it is now live on the marketplace.

{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ListingChangesRequested, Name: "Listing changes requested (seller)", Always: true,
			Description: "Sent to a seller when a reviewer sends their listing back to draft with a note. Always sent.",
			Variables:   marketVars(Variable{"Note", "What the reviewer asked to change", "Add a plain description of what the product does."}),
			Subject:     "Changes needed before {{.Listing}} can go live",
			Body: `Hi {{.Name}},

A reviewer looked at {{.Listing}} and asked for changes before it can go live:

{{.Note}}

Your listing is a draft again. Update it and publish it to send it back for review.

{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ChannelReviewApproved, Name: "Channel revenue reviewed (seller)", Always: true,
			Description: "Sent to a seller when staff approve the revenue exports for their social channel. Always sent.",
			Variables:   marketVars(),
			Subject:     "We reviewed the revenue for {{.Listing}}",
			Body: `Hi {{.Name}},

We checked the revenue exports you sent for {{.Listing}} against the monthly revenue you stated. Your listing shows the date of our review.

If you change the channel link, its revenue or the currency, you'll need a new review.

{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ChannelReviewDeclined, Name: "Channel revenue review declined (seller)", Always: true,
			Description: "Sent to a seller when staff decline the revenue exports for their social channel. The reason is the one the admin typed. Always sent.",
			Variables:   marketVars(Variable{"Reason", "The reason the admin gave", "The export covers one month only. Send the last 12 months."}),
			Subject:     "We couldn't approve the revenue for {{.Listing}}",
			Body: `Hi {{.Name}},

We looked at the revenue exports you sent for {{.Listing}} and couldn't approve them.

Reason:
{{.Reason}}

You can send new exports from your listing page:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: DealSupportMessage, Name: "Message from support (deal)", Always: true,
			Description: "Sent to the buyer and the seller when Product Exit support posts a message to them on a disputed deal. Always sent.",
			Variables:   marketVars(Variable{"Message", "What support wrote", "Please upload the invoice by Friday."}),
			Subject:     "{{.Listing}}: a message from Product Exit support",
			Body: `Hi {{.Name}},

Product Exit support wrote on the deal for {{.Listing}}:

{{.Message}}

Reply in the deal room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: DealDisputeResolved, Name: "Dispute resolved (deal)", Always: true,
			Description: "Sent to the buyer and the seller when staff resolve the issue opened on a deal. Always sent.",
			Variables:   marketVars(Variable{"Outcome", "What happens next", "The deal is back on track."}, Variable{"Note", "The note staff recorded", "Both parties agreed on a new handover date."}),
			Subject:     "{{.Listing}}: the issue was resolved",
			Body: `Hi {{.Name}},

Product Exit support resolved the issue on the deal for {{.Listing}}.

{{.Outcome}}

Note from support:
{{.Note}}

Details are in the deal room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: TermsUpdated, Name: "Legal update", Always: true,
			Description: "Sent to every active member at least 14 days before a Terms or Privacy Policy change that needs re-acceptance takes effect. Always sent.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Document", "The document that changed", "Terms of Service"},
				{"Effective", "When the new version takes effect", "December 15, 2026"},
				{"URL", "Link to read the new version", "https://productexit.example/legal/terms"},
			},
			Subject: "We're updating our {{.Document}}",
			Body: `Hi {{.Name}},

We're updating our {{.Document}}. The new version takes effect on {{.Effective}}.

Read it here:
{{.URL}}

When you next sign in after that date you'll be asked to accept it before you can make offers, bid or message sellers.

The Product Exit team
`,
		},
		{
			Key: OfferCountered, Name: "Counter-offer", Category: CategoryOffers,
			Description: "Sent to the other side when a seller counters an offer, or a buyer counters back. Skipped if they turned off offer emails.",
			Variables: marketVars(
				Variable{"From", "Who made the counter-offer", "The seller"},
				vAmount,
				Variable{"Message", "Their note", "I can do $55,000 with a 14-day inspection."},
				Variable{"Expires", "When it expires", "December 1, 2026"},
			),
			Subject: "{{.From}} countered your offer on {{.Listing}}",
			Body: `Hi {{.Name}},

{{.From}} countered with {{.Amount}} on {{.Listing}}.

{{.Message}}

You can accept, decline or counter back until {{.Expires}}:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: CounterAccepted, Name: "Counter-offer accepted (seller)", Always: true,
			Description: "Sent to a seller when the buyer accepts their counter-offer. A deal starts, so it is always sent.",
			Variables:   marketVars(Variable{"Buyer", "The buyer's display name", "Priya Shah"}, vAmount),
			Subject:     "{{.Buyer}} accepted your counter-offer on {{.Listing}}",
			Body: `Hi {{.Name}},

{{.Buyer}} accepted your counter-offer of {{.Amount}} on {{.Listing}}. A deal room is open.

Sign the agreements to continue:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: CounterDeclined, Name: "Counter-offer declined (seller)", Category: CategoryOffers,
			Description: "Sent to a seller when the buyer declines their counter-offer. Skipped if they turned off offer emails.",
			Variables:   marketVars(Variable{"Buyer", "The buyer's display name", "Priya Shah"}, vAmount),
			Subject:     "{{.Buyer}} declined your counter-offer on {{.Listing}}",
			Body: `Hi {{.Name}},

{{.Buyer}} declined your {{.Amount}} counter-offer on {{.Listing}}.

Your offers:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: OfferExpired, Name: "Offer expired", Category: CategoryOffers,
			Description: "Sent to both sides when an open offer or counter-offer runs past its expiry. Skipped if they turned off offer emails.",
			Variables:   marketVars(vAmount),
			Subject:     "The {{.Amount}} offer on {{.Listing}} expired",
			Body: `Hi {{.Name}},

The {{.Amount}} offer on {{.Listing}} wasn't answered in time and has expired.

{{.URL}}

The Product Exit team
`,
		},
	}...)
}
