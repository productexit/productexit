package emailtpl

// ListingWeeklyReport is the weekly summary a seller gets for each published listing.
const ListingWeeklyReport = "listing_weekly_report"

// weeklyReportBlocks is the report's built-in layout. The offer to feature the
// listing shows only while there is one (FeaturePrice).
var weeklyReportBlocks = []Block{
	{Type: BlockHeading, Text: "{{.Listing}}: last 7 days", Size: 24, SpaceBelow: 16},
	{Type: BlockText, Text: "Hi {{.Name}}, here's how your listing did.", SpaceBelow: 16},
	{Type: BlockStats, SpaceBelow: 12, Stats: []Stat{
		{Value: "{{.Views}}", Label: "Views"}, {Value: "{{.Watchers}}", Label: "Watchers"},
		{Value: "{{.Inquiries}}", Label: "New inquiries"}, {Value: "{{.Offers}}", Label: "New offers and bids"},
	}},
	{Type: BlockText, Text: "{{.Visitors}} unique visitors, {{.AgentViews}} views by AI agents, {{.NewWatchers}} new watchers.", Size: 14, SpaceBelow: 20},
	{Type: BlockText, Text: "**Tip:** {{.Tip}}", SpaceBelow: 20},
	{Type: BlockButton, Label: "See full analytics", URL: "{{.URL}}", SpaceBelow: 28},
	{Type: BlockBox, ShowIf: "FeaturePrice", Color: "#eef4fb", BorderColor: "#c9dcf0", SpaceBelow: 28, Blocks: []Block{
		{Type: BlockHeading, Text: "Get seen on the front page", Size: 18, SpaceBelow: 8},
		{Type: BlockText, Text: "Feature {{.Listing}} on the Product Exit homepage for {{.FeatureDays}} days for {{.FeaturePrice}}.", SpaceBelow: 14},
		{Type: BlockButton, Label: "Feature it", URL: "{{.FeatureURL}}", SpaceBelow: 10},
		{Type: BlockText, Text: "The homepage shows six featured listings at a time and takes turns.", Size: 13},
	}},
	{Type: BlockHeading, Text: "Get the Product Exit app", Size: 18, SpaceBelow: 6},
	{Type: BlockText, Text: "Reply to buyers and follow your offers from your phone.", SpaceBelow: 12},
	{Type: BlockApps, SpaceBelow: 16},
}

func init() {
	defs = append(defs, Def{
		Key: ListingWeeklyReport, Name: "Weekly listing report", Category: CategoryReports,
		Description: "Sent weekly, in the seller's time zone, for each published listing: the past week's views, watchers, inquiries and offers, one tip, an offer to feature the listing and links to the apps. Skipped if they turned off weekly reports.",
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
			{"FeaturePrice", "What featuring the listing costs. Empty when it is already featured or featuring isn't on sale", "$9.99"},
			{"FeatureDays", "How many days that is for. Empty with the price", "7"},
			{"FeatureURL", "Link to feature the listing. Empty with the price", "https://productexit.example/studio/listings/123#feature"},
		},
		Optional: []string{"FeaturePrice", "FeatureDays", "FeatureURL"},
		Subject:  "{{.Listing}}: {{.Views}} views last week",
		Body:     TextTemplate(weeklyReportBlocks),
		Blocks:   weeklyReportBlocks,
	})
}
