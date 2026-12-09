package emailtpl

// Listing boost emails (epic 32 phase B). They go to the seller who bought the
// boost, through the outbox, and never carry an email address or a buyer's
// identity.
const (
	BoostReviewReady      = "boost_review_ready"
	BoostChangesRequested = "boost_changes_requested"
	BoostLive             = "boost_live"
	BoostPaused           = "boost_paused"
	BoostResumed          = "boost_resumed"
	BoostEnded            = "boost_ended"
	BoostNotStarted       = "boost_not_started"
)

var vBoostPackage = Variable{"Package", "The boost package bought", "Boost, 7 days"}

func init() {
	defs = append(defs,
		Def{
			Key: BoostReviewReady, Name: "Boost ad ready to review (seller)", Always: true,
			Description: "Sent when a boost's ad is ready for the seller to approve: after payment, and again when the ad had to be remade.",
			Variables:   marketVars(vBoostPackage),
			Subject:     "Your ad for {{.Listing}} is ready to review",
			Body: `Hi {{.Name}},

Your ad for {{.Listing}} ({{.Package}}) is ready to review. Check the images and the text, edit the text if you like, and approve it in Studio:
{{.URL}}

Our team reviews every ad too. It starts once you have both approved it.

The Product Exit team
`,
		},
		Def{
			Key: BoostChangesRequested, Name: "Boost ad needs changes (seller)", Always: true,
			Description: "Sent when staff ask the seller to change a boost's ad text before it can run.",
			Variables:   marketVars(vBoostPackage, Variable{"Note", "What staff asked for", "Please describe the product rather than the income it makes."}),
			Subject:     "Your ad for {{.Listing}} needs a change",
			Body: `Hi {{.Name}},

Before your ad for {{.Listing}} can run, we need a change:

{{.Note}}

Edit the ad text and approve it again in Studio:
{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: BoostLive, Name: "Boost started (seller)", Category: CategoryReports,
			Description: "Sent when a boost's ad starts running.",
			Variables:   marketVars(vBoostPackage, Variable{"Ends", "When the boost is due to end", "March 11, 2026"}),
			Subject:     "Your boost for {{.Listing}} is live",
			Body: `Hi {{.Name}},

Your ad for {{.Listing}} is running. The boost is due to end on {{.Ends}}.

Follow its reach, clicks and the visits it brings in Studio:
{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: BoostPaused, Name: "Boost paused (seller)", Category: CategoryReports,
			Description: "Sent when a boost is paused: the listing went under offer, the ad had to be remade, or staff paused it.",
			Variables:   marketVars(Variable{"Reason", "Why it is paused, in plain words", "Paused while the listing is under offer."}),
			Subject:     "Your boost for {{.Listing}} is paused",
			Body: `Hi {{.Name}},

Your boost for {{.Listing}} is paused. {{.Reason}}

The days it is paused are added back when it resumes. Details in Studio:
{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: BoostResumed, Name: "Boost resumed (seller)", Category: CategoryReports,
			Description: "Sent when a paused boost runs again.",
			Variables:   marketVars(Variable{"Ends", "The new end date, with the paused time added", "March 14, 2026"}),
			Subject:     "Your boost for {{.Listing}} is running again",
			Body: `Hi {{.Name}},

Your boost for {{.Listing}} is running again. With the paused time added back, it now ends on {{.Ends}}.

{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: BoostEnded, Name: "Boost results (seller)", Category: CategoryReports,
			Description: "Sent a couple of days after a boost ends, once the ad platform's figures are in: the results, any refund, and a one-click \"would you boost again?\".",
			Variables: marketVars(
				Variable{"Reason", "Why it ended", "The boost ran its full length."},
				Variable{"Reach", "People reached", "12,400"},
				Variable{"Impressions", "Times the ad was shown", "31,050"},
				Variable{"Clicks", "Clicks to the listing", "412"},
				Variable{"Spend", "Ad spend against the budget", "$198.40 of $200.00"},
				Variable{"PaidViews", "Listing views from the ad during the boost", "377"},
				Variable{"NDARequests", "NDA requests during the boost", "4"},
				Variable{"Messages", "New conversations during the boost", "3"},
				Variable{"Offers", "New offers during the boost", "1"},
				Variable{"Refund", "The refund line, or nothing", "Because the ad reached fewer people than promised, we're refunding $40.00."},
				Variable{"YesURL", "One-click answer: would boost again", "https://productexit.example/api/v1/boosts/survey?token=..."},
				Variable{"NoURL", "One-click answer: would not boost again", "https://productexit.example/api/v1/boosts/survey?token=..."},
			),
			Subject: "Your boost for {{.Listing}}: the results",
			Body: `Hi {{.Name}},

Your boost for {{.Listing}} has ended. {{.Reason}}

People reached: {{.Reach}}
Times shown: {{.Impressions}}
Clicks: {{.Clicks}}
Ad spend: {{.Spend}}

During your boost, your listing had:
Views from the ad: {{.PaidViews}}
NDA requests: {{.NDARequests}}
New conversations: {{.Messages}}
New offers: {{.Offers}}
{{if .Refund}}
{{.Refund}}
{{end}}
Would you boost a listing again?
Yes: {{.YesURL}}
No: {{.NoURL}}

The full results are in Studio:
{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: BoostNotStarted, Name: "Boost didn't start (seller)", Always: true,
			Description: "Sent when a paid boost can't run: the listing stopped being eligible before payment arrived, or the ad was refused. Says a full refund is on its way.",
			Variables:   marketVars(vBoostPackage, Variable{"Reason", "Why it didn't start", "The listing went under offer before the payment arrived."}),
			Subject:     "Your boost for {{.Listing}} didn't start",
			Body: `Hi {{.Name}},

Your boost for {{.Listing}} ({{.Package}}) won't run. {{.Reason}}

We're refunding the full price to your original payment method. It can take a few days to appear.

{{.URL}}

The Product Exit team
`,
		},
	)
}
