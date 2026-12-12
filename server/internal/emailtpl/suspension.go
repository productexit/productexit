package emailtpl

// Emails about bids that were voided: a removed auction, or a bidder whose
// account was suspended.
const (
	AuctionCancelled = "auction_cancelled"
	BidsVoided       = "bids_voided"
)

func init() {
	defs = append(defs, []Def{
		{
			Key: AuctionCancelled, Name: "Auction cancelled (bidder)", Always: true,
			Description: "Sent to everyone with a bid on a live auction when staff remove the listing. Their bids no longer stand, so it is always sent.",
			Variables:   marketVars(Variable{"YourBid", "The bidder's highest bid, in the listing's currency", "$12,500"}),
			Subject:     "The auction for {{.Listing}} was cancelled",
			Body: `Hi {{.Name}},

Product Exit removed the auction for {{.Listing}} from the marketplace. Your bid of {{.YourBid}} has been cancelled, and you owe nothing.

Browse other listings:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: BidsVoided, Name: "Bids cancelled on your auction (seller)", Category: CategoryBids,
			Description: "Sent to a seller when Product Exit cancels a bidder's bids on their live auction (the bidder's account was suspended). Skipped if they turned off bid emails.",
			Variables:   marketVars(Variable{"Summary", "The auction's high bid now", "The highest bid is now $9,000."}),
			Subject:     "Bids on {{.Listing}} were cancelled",
			Body: `Hi {{.Name}},

Product Exit cancelled one bidder's bids on your auction for {{.Listing}}. {{.Summary}}

The auction carries on as before:
{{.URL}}

The Product Exit team
`,
		},
	}...)
}
