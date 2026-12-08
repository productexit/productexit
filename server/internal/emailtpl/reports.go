package emailtpl

// ListingWeeklyReport is the Monday summary a seller gets for each published listing.
const ListingWeeklyReport = "listing_weekly_report"

func init() {
	defs = append(defs, Def{
		Key: ListingWeeklyReport, Name: "Weekly listing report", Category: CategoryReports,
		Description: "Sent on Mondays (09:00 in the seller's time zone) for each published listing: the past week's views, watchers, inquiries and offers, and one tip. Skipped if they turned off weekly reports.",
		Variables: []Variable{
			{"Name", "The seller's display name", "Alex Rivera"},
			{"Listing", "The listing's name", "Acme Analytics"},
			{"Views", "Views in the last 7 days, AI agents included", "128"},
			{"AgentViews", "Of those, views by AI agents (ChatGPT, Claude, Perplexity...) fetching for someone", "12"},
			{"Visitors", "Unique visitors in the last 7 days (counted per day)", "97"},
			{"Watchers", "People watching the listing now", "9"},
			{"NewWatchers", "Watchers added in the last 7 days", "3"},
			{"Inquiries", "New conversations in the last 7 days", "2"},
			{"Offers", "New offers and bids in the last 7 days", "1"},
			{"Tip", "One suggestion to improve the listing", "Add a short demo video: listings with one get more inquiries."},
			{"URL", "Link to the listing's analytics", "https://productexit.example/studio/listings/123?tab=analytics"},
		},
		Subject: "{{.Listing}}: {{.Views}} views last week",
		Body: `Hi {{.Name}},

Here's how {{.Listing}} did in the last 7 days:

Views: {{.Views}} ({{.Visitors}} unique visitors, {{.AgentViews}} by AI agents)
Watchers: {{.Watchers}} ({{.NewWatchers}} new)
New inquiries: {{.Inquiries}}
New offers and bids: {{.Offers}}

Tip: {{.Tip}}

Full analytics:
{{.URL}}

The Product Exit team
`,
	})
}
