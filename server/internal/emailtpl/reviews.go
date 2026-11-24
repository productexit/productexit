package emailtpl

// Review emails, sent through the outbox after a deal completes.
const (
	DealReviewRequest  = "deal_review_request"
	DealReviewReminder = "deal_review_reminder"
)

func init() {
	vars := []Variable{
		{"Name", "The recipient's display name", "Alex Rivera"},
		{"Listing", "The listing's name, or \"Confidential listing\" while its NDA hides it from the recipient", "Acme Analytics"},
		{"Other", "The other party's display name", "Sam Lee"},
		{"Days", "Days left to leave the review", "53"},
		{"URL", "Link to the deal room", "https://productexit.example/deals/123"},
	}
	defs = append(defs,
		Def{
			Key: DealReviewRequest, Name: "Review request (deal)", Category: CategoryDeals,
			Description: "Sent to the buyer and the seller when a deal completes, asking each to review the other.",
			Variables:   vars,
			Subject:     "{{.Listing}}: how did it go with {{.Other}}?",
			Body: `Hi {{.Name}},

The deal for {{.Listing}} is complete. Please review {{.Other}}. Reviews stay hidden until you have both written one, or 14 days pass, so neither of you can react to the other.

You have {{.Days}} days to leave yours:
{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: DealReviewReminder, Name: "Review reminder (deal)", Category: CategoryDeals,
			Description: "Sent 7 days after a deal completes to a party who has not reviewed yet.",
			Variables:   vars,
			Subject:     "Reminder: review {{.Other}} for {{.Listing}}",
			Body: `Hi {{.Name}},

You haven't reviewed {{.Other}} for {{.Listing}} yet. It takes a minute and helps the next buyer or seller. You have {{.Days}} days left.

Leave your review:
{{.URL}}

The Product Exit team
`,
		},
	)
}

// ReviewPublished tells a reviewee a review about them went public.
const ReviewPublished = "review_published"

func init() {
	defs = append(defs, Def{
		Key: ReviewPublished, Name: "Review published (deal)", Category: CategoryDeals,
		Description: "Sent to a person when a review about them goes public, so they can reply.",
		Variables: []Variable{
			{"Name", "The recipient's display name", "Alex Rivera"},
			{"Listing", "The listing's name, or \"Confidential listing\" while its NDA hides it from the recipient", "Acme Analytics"},
			{"URL", "Link to the deal room, where they can read and reply", "https://productexit.example/deals/123"},
		},
		Subject: "A review about you for {{.Listing}} is now public",
		Body: `Hi {{.Name}},

The review for the {{.Listing}} deal is now public on your profile. You can post one public reply.

Read it in the deal room:
{{.URL}}

The Product Exit team
`,
	})
}
