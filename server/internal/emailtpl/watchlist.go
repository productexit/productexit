package emailtpl

// Watchlist and saved-search emails. All respect the watchlist preference.
const (
	WatchlistUpdate   = "watchlist_update"
	SavedSearchMatch  = "saved_search_match"
	SavedSearchDigest = "saved_search_digest"
)

func init() {
	defs = append(defs, []Def{
		{
			Key: WatchlistUpdate, Name: "Watchlist update", Category: CategoryWatchlist,
			Description: "One email, at most once an hour, listing what changed on the listings someone watches. Skipped if they turned off watchlist emails.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Changes", "A line per change, with the listing's link", "• Acme Analytics: price dropped from $60,000 to $55,000"},
				{"Count", "How many changes", "2"},
				{"URL", "Link to the watchlist", "https://productexit.example/watchlist"},
			},
			Subject: "{{.Count}} update(s) on listings you're watching",
			Body: `Hi {{.Name}},

Here's what changed on the listings you're watching:

{{.Changes}}

Your watchlist:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: SavedSearchMatch, Name: "New listing matches a saved search", Category: CategoryWatchlist,
			Description: "Sent right away when a new listing matches a saved search set to instant alerts. Skipped if they turned off watchlist emails.",
			Variables: marketVars(
				Variable{"Search", "The saved search's name", "SaaS · $10k–50k"},
				Variable{"Tagline", "The listing's tagline", "Billing for freelancers"},
				Variable{"Price", "The asking price", "$25,000"},
				Variable{"Summary", "Price, MRR and age on one line", "$25,000 · MRR $1,200 · 18 months old"},
			),
			Subject: "New listing for “{{.Search}}”: {{.Listing}}",
			Body: `Hi {{.Name}},

A new listing matches your saved search “{{.Search}}”:

{{.Listing}}
{{.Tagline}}
{{.Summary}}

{{.URL}}

Change or turn off alerts in your saved searches.

The Product Exit team
`,
		},
		{
			Key: SavedSearchDigest, Name: "Saved-search digest", Category: CategoryWatchlist,
			Description: "A daily or weekly summary of new listings matching saved searches, at 09:00 in the person's time zone. Skipped if they turned off watchlist emails.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Listings", "Up to ten listings: name, tagline, price, MRR and link", "Acme Analytics: Billing for freelancers\n$25,000 · MRR $1,200\nhttps://productexit.example/listings/acme-12345678"},
				{"Count", "How many new listings", "3"},
				{"More", "A line about listings beyond the first ten, or empty", "…and 2 more on the marketplace."},
				{"URL", "Link to the saved searches", "https://productexit.example/account/saved-searches"},
			},
			Subject: "{{.Count}} new listing(s) match your saved searches",
			Body: `Hi {{.Name}},

New on Product Exit since your last digest:

{{.Listings}}

{{.More}}

Your saved searches:
{{.URL}}

The Product Exit team
`,
		},
	}...)
}
