package emailtpl

// Growth emails: the weekly digest and matchmaking invitations.
const (
	NewsletterConfirm = "newsletter_confirm"
	WeeklyDigest      = "weekly_digest"
	ListingInvitation = "listing_invitation"
)

func init() {
	defs = append(defs, []Def{
		{
			Key: NewsletterConfirm, Name: "Newsletter confirmation", Always: true,
			Description: "Sent when someone signs up for the weekly digest on /newsletter. Nothing else is sent until they open the link.",
			Variables: []Variable{
				{"URL", "The link that confirms the subscription", "https://productexit.example/newsletter/confirm?token=abc123"},
				{"Hours", "How many hours the link stays valid", "48"},
			},
			Subject: "Confirm your Product Exit weekly digest",
			Body: `Hi,

Someone asked to send the Product Exit weekly digest to this address. To start receiving it, open this link within {{.Hours}} hours:

{{.URL}}

If you didn't ask for it, ignore this email. We won't send anything else.

The Product Exit team
`,
		},
		{
			Key: WeeklyDigest, Name: "Weekly digest", Category: CategoryDigest,
			Description: "Monday's email of the week's best new listings, recent sales and one guide. Sent in batches to subscribers and to users who have it on.",
			Variables: []Variable{
				{"Name", "The recipient's display name, or \"there\" for a subscriber without an account", "Alex Rivera"},
				{"Listings", "This week's new listings with their figures and links", "Acme Analytics: Billing for freelancers\n$25,000 · MRR $1,200\nhttps://productexit.example/listings/acme-12345678"},
				{"Sold", "Newly sold listings with their multiples", "Developer tools · $10k–$50k · 3.1× ARR\nhttps://productexit.example/sold/123"},
				{"Guide", "One guide with its link", "How escrow works\nhttps://productexit.example/guides/how-escrow-works"},
				{"URL", "Link to the marketplace", "https://productexit.example/"},
			},
			Subject: "This week on Product Exit",
			Body: `Hi {{.Name}},

NEW THIS WEEK

{{.Listings}}

RECENTLY SOLD

{{.Sold}}

WORTH A READ

{{.Guide}}

Browse every listing:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ListingInvitation, Name: "Listing invitation (buyer)", Category: CategoryInvitations,
			Description: "Sent to a matched buyer when a seller invites them to look at a listing. Buyers can turn invitations off.",
			Variables:   marketVars(Variable{"Summary", "Price, MRR and age on one line", "$25,000 · MRR $1,200 · 18 months old"}),
			Subject:     "You might be interested in {{.Listing}}",
			Body: `Hi {{.Name}},

You might be interested in {{.Listing}}. It matches what you've told us you're looking for.

{{.Summary}}

Take a look, or tell us it isn't for you:
{{.URL}}

The Product Exit team
`,
		},
	}...)
}
