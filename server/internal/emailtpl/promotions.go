package emailtpl

// Listing plan and featured placement emails, sent to the seller.
const (
	FeaturedEnding   = "featured_ending"
	PlanNotPublished = "plan_not_published"
)

func init() {
	defs = append(defs,
		Def{
			Key: FeaturedEnding, Name: "Featured placement ending (seller)", Always: true,
			Description: "Sent two days before a listing's last featured placement ends.",
			Variables:   marketVars(Variable{"Ends", "When the placement ends", "March 4, 2026"}),
			Subject:     "{{.Listing}} stops being featured on {{.Ends}}",
			Body: `Hi {{.Name}},

The featured placement for {{.Listing}} ends on {{.Ends}}. Your listing stays live; it just leaves the featured strip.

You can feature it again from Studio:
{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: PlanNotPublished, Name: "Plan paid, listing not published (seller)", Always: true,
			Description: "Sent when a seller's plan payment succeeds but the listing can no longer be published automatically.",
			Variables:   marketVars(Variable{"Reason", "What is stopping it", "Finish the readiness checklist first (1 left)."}),
			Subject:     "Your payment went through, but {{.Listing}} isn't published yet",
			Body: `Hi {{.Name}},

Your plan payment for {{.Listing}} succeeded, but we couldn't publish the listing:

{{.Reason}}

Your plan is saved. Fix that in Studio and publish; you won't be charged again.

{{.URL}}

The Product Exit team
`,
		},
	)
}
