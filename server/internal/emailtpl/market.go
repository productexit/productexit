package emailtpl

// Marketplace event emails. The notification sender fills Name (the
// recipient's display name) and URL (the deep link) for every one of them.
const (
	OfferReceived             = "offer_received"
	OfferAccepted             = "offer_accepted"
	OfferDeclined             = "offer_declined"
	OfferWithdrawn            = "offer_withdrawn"
	BidReceived               = "bid_received"
	AuctionWon                = "auction_won"
	AuctionEndedSeller        = "auction_ended_seller"
	AuctionReserveNotMet      = "auction_reserve_not_met"
	DealAgreementsReady       = "deal_agreements_ready"
	DealAwaitingFunding       = "deal_awaiting_funding"
	DealFunded                = "deal_funded"
	DealHandoverItemSent      = "deal_handover_item_sent"
	DealHandoverItemConfirmed = "deal_handover_item_confirmed"
	DealInspectionStarted     = "deal_inspection_started"
	DealCompleted             = "deal_completed"
	DealCancelled             = "deal_cancelled"
	DealRefunded              = "deal_refunded"
	DealDisputeOpened         = "deal_dispute_opened"
	NewMessage                = "new_message"
	NDADeclined               = "nda_declined"
	ProofOfFundsExpiring      = "proof_of_funds_expiring"
)

// marketVars is the placeholder list for a market email: the recipient, the
// listing, the email's own values, then the link.
func marketVars(extra ...Variable) []Variable {
	out := []Variable{
		{"Name", "The recipient's display name", "Alex Rivera"},
		{"Listing", "The listing's name, or \"Confidential listing\" while its NDA hides it from the recipient", "Acme Analytics"},
	}
	out = append(out, extra...)
	return append(out, Variable{"URL", "Link to the right page on Sellbility", "https://sellbility.example/deals/123"})
}

var (
	vAmount = Variable{"Amount", "The amount, formatted as dollars", "$12,500"}
	vNext   = Variable{"Next", "What this person needs to do next", "Review and sign the agreements."}
)

func init() {
	defs = append(defs, Def{
		Key: ProofOfFundsExpiring, Name: "Proof of funds expiring", Always: true,
		Description: "Sent 7 days before a verified proof of funds expires. Always sent, so a buyer can upload a new statement in time.",
		Variables: []Variable{
			{"Name", "The recipient's display name", "Alex Rivera"},
			{"Tier", "The verified tier sellers see", "$50k–$250k"},
			{"Date", "The date the verification expires", "February 22, 2027"},
			{"URL", "Link to the buyer profile", "https://sellbility.example/account/buyer-profile"},
		},
		Subject: "Your proof of funds expires on {{.Date}}",
		Body: `Hi {{.Name}},

Your proof of funds ({{.Tier}}) expires on {{.Date}}. After that, sellers who require verified funds won't see the badge on your offers.

Upload a new bank or brokerage statement to keep it:
{{.URL}}

The Sellbility team
`,
	})
	defs = append(defs, []Def{
		{
			Key: OfferReceived, Name: "New offer (seller)", Category: CategoryOffers,
			Description: "Sent to a seller when a buyer makes an offer on their listing. Skipped if they turned off offer emails.",
			Variables:   marketVars(Variable{"Buyer", "The buyer's display name", "Priya Shah"}, vAmount, Variable{"Message", "The buyer's note, or \"No message.\"", "Happy to move fast."}),
			Subject:     "New offer on {{.Listing}}: {{.Amount}}",
			Body: `Hi {{.Name}},

{{.Buyer}} offered {{.Amount}} for {{.Listing}}.

Message: {{.Message}}

Review the offer and accept or decline it:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: OfferAccepted, Name: "Offer accepted (buyer)", Always: true,
			Description: "Sent to a buyer when the seller accepts their offer. This starts a deal, so it is always sent.",
			Variables:   marketVars(Variable{"Seller", "The seller's display name", "Marcus Lee"}, vAmount),
			Subject:     "{{.Seller}} accepted your offer on {{.Listing}}",
			Body: `Hi {{.Name}},

Good news: {{.Seller}} accepted your {{.Amount}} offer for {{.Listing}}. A deal room is open.

Next, review and sign the agreements:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: OfferDeclined, Name: "Offer declined (buyer)", Category: CategoryOffers,
			Description: "Sent to a buyer when the seller declines their offer. Skipped if they turned off offer emails.",
			Variables:   marketVars(vAmount),
			Subject:     "Your offer on {{.Listing}} was declined",
			Body: `Hi {{.Name}},

The seller declined your {{.Amount}} offer for {{.Listing}}.

You can make a new offer or keep browsing:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: OfferWithdrawn, Name: "Offer withdrawn (seller)", Category: CategoryOffers,
			Description: "Sent to a seller when a buyer withdraws an open offer. Skipped if they turned off offer emails.",
			Variables:   marketVars(Variable{"Buyer", "The buyer's display name", "Priya Shah"}, vAmount),
			Subject:     "Offer withdrawn on {{.Listing}}",
			Body: `Hi {{.Name}},

{{.Buyer}} withdrew their {{.Amount}} offer for {{.Listing}}.

Your other offers:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: BidReceived, Name: "New bid (seller)", Category: CategoryBids,
			Description: "Sent to a seller when someone bids on their auction. Skipped if they turned off bid emails.",
			Variables:   marketVars(vAmount, Variable{"BidCount", "How many bids the auction has now", "4"}),
			Subject:     "New bid on {{.Listing}}: {{.Amount}}",
			Body: `Hi {{.Name}},

There's a new high bid of {{.Amount}} on {{.Listing}}. The auction now has {{.BidCount}} bid(s).

Watch it live:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: AuctionWon, Name: "Auction won (buyer)", Always: true,
			Description: "Sent to the winning bidder when an auction closes with its reserve met. This starts a deal, so it is always sent.",
			Variables:   marketVars(vAmount),
			Subject:     "You won the auction for {{.Listing}}",
			Body: `Hi {{.Name}},

You won {{.Listing}} with a bid of {{.Amount}}. A deal room is open.

Next, review and sign the agreements:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: AuctionEndedSeller, Name: "Auction sold (seller)", Always: true,
			Description: "Sent to a seller when their auction closes with its reserve met. This starts a deal, so it is always sent.",
			Variables:   marketVars(vAmount),
			Subject:     "Your auction for {{.Listing}} sold for {{.Amount}}",
			Body: `Hi {{.Name}},

Your auction for {{.Listing}} ended with a winning bid of {{.Amount}}. A deal room is open.

Next, review and sign the agreements:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: AuctionReserveNotMet, Name: "Auction ended, reserve not met (seller)", Always: true,
			Description: "Sent to a seller when their auction ends without reaching the reserve price.",
			Variables:   marketVars(Variable{"Summary", "How the auction ended", "The highest bid was $9,000."}),
			Subject:     "Your auction for {{.Listing}} ended without a sale",
			Body: `Hi {{.Name}},

Your auction for {{.Listing}} ended and the reserve price wasn't met. {{.Summary}}

You can review the listing and decide what to do next:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealAgreementsReady, Name: "Deal agreements waiting (deal)", Category: CategoryDeals,
			Description: "Sent to one party when the other signs an agreement and the rest are waiting on them. Sent once per deal and person.",
			Variables:   marketVars(Variable{"Other", "The other party's display name", "Marcus Lee"}, vNext),
			Subject:     "{{.Other}} signed: your agreements for {{.Listing}} are waiting",
			Body: `Hi {{.Name}},

{{.Other}} has signed an agreement for {{.Listing}}. {{.Next}}

Open the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealAwaitingFunding, Name: "Deal awaiting funding (deal)", Category: CategoryDeals,
			Description: "Sent to the buyer and the seller when every agreement is signed and the deal moves to funding.",
			Variables:   marketVars(vNext),
			Subject:     "{{.Listing}}: agreements signed, funding is next",
			Body: `Hi {{.Name}},

Every agreement for {{.Listing}} is signed. {{.Next}}

Open the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealFunded, Name: "Deal funded (deal)", Category: CategoryDeals,
			Description: "Sent to the buyer and the seller when Escrow.com confirms the payment is secured.",
			Variables:   marketVars(vNext),
			Subject:     "{{.Listing}}: payment is secured in escrow",
			Body: `Hi {{.Name}},

The payment for {{.Listing}} is secured in escrow. {{.Next}}

Open the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealHandoverItemSent, Name: "Handover item sent (buyer)", Category: CategoryDeals,
			Description: "Sent to the buyer when the seller marks an asset as transferred, so they can check it and confirm.",
			Variables:   marketVars(Variable{"Item", "The asset that was sent", "GitHub repository"}),
			Subject:     "{{.Item}} was sent for {{.Listing}}",
			Body: `Hi {{.Name}},

The seller marked "{{.Item}}" as sent for {{.Listing}}. Check that you have it, then confirm receipt:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealHandoverItemConfirmed, Name: "Handover item confirmed (seller)", Category: CategoryDeals,
			Description: "Sent to the seller when the buyer confirms they received an asset.",
			Variables:   marketVars(Variable{"Item", "The asset that was confirmed", "GitHub repository"}),
			Subject:     "{{.Item}} was confirmed for {{.Listing}}",
			Body: `Hi {{.Name}},

The buyer confirmed they received "{{.Item}}" for {{.Listing}}.

Track the handover:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealInspectionStarted, Name: "Inspection started (deal)", Category: CategoryDeals,
			Description: "Sent to the buyer and the seller when every asset is confirmed and the inspection period begins.",
			Variables:   marketVars(Variable{"Days", "How long the inspection period lasts", "7"}, vNext),
			Subject:     "{{.Listing}}: the {{.Days}}-day inspection has started",
			Body: `Hi {{.Name}},

Every asset for {{.Listing}} has been confirmed, so the {{.Days}}-day inspection period has started. {{.Next}}

Open the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealCompleted, Name: "Deal completed (deal)", Category: CategoryDeals,
			Description: "Sent to the buyer and the seller when Escrow.com releases the payment and the deal closes.",
			Variables:   marketVars(vAmount, vNext),
			Subject:     "{{.Listing}}: the deal is complete",
			Body: `Hi {{.Name}},

The deal for {{.Listing}} is complete. The {{.Amount}} payment was released. {{.Next}}

Open the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealCancelled, Name: "Deal cancelled (deal)", Always: true,
			Description: "Sent to the buyer and the seller when a deal is cancelled. Always sent.",
			Variables:   marketVars(),
			Subject:     "{{.Listing}}: the deal was cancelled",
			Body: `Hi {{.Name}},

The deal for {{.Listing}} was cancelled.

Details are in the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealRefunded, Name: "Deal refunded (deal)", Always: true,
			Description: "Sent to the buyer and the seller when Escrow.com returns the payment to the buyer. Always sent.",
			Variables:   marketVars(vAmount),
			Subject:     "{{.Listing}}: the payment was refunded",
			Body: `Hi {{.Name}},

Escrow.com refunded the {{.Amount}} payment for {{.Listing}} to the buyer, and the deal is closed.

Details are in the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: DealDisputeOpened, Name: "Dispute opened (deal)", Always: true,
			Description: "Sent to the other party when someone opens an issue on a deal. The deal is paused until it is resolved. Always sent.",
			Variables:   marketVars(Variable{"Opener", "Who opened the issue", "The buyer"}),
			Subject:     "{{.Listing}}: an issue was opened on your deal",
			Body: `Hi {{.Name}},

{{.Opener}} opened an issue on the deal for {{.Listing}}. The deal is paused until it is resolved.

Read the issue and reply in the deal room:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: NewMessage, Name: "Unread messages", Category: CategoryMessages,
			Description: "Sent when someone has unread messages in a conversation, about 10 minutes after the first one. Not sent if they read it in time, and not repeated until they do.",
			Variables: marketVars(
				Variable{"Sender", "Who wrote the first unread message", "Priya Shah"},
				Variable{"Preview", "The start of the first unread message, as plain text", "Hi, is the repo included in the sale?"},
				Variable{"Count", "How many unread messages there are", "3"},
			),
			Subject: "{{.Sender}} sent you a message about {{.Listing}}",
			Body: `Hi {{.Name}},

You have {{.Count}} unread message(s) from {{.Sender}} about {{.Listing}}:

"{{.Preview}}"

Read and reply:
{{.URL}}

The Sellbility team
`,
		},
		{
			Key: NDADeclined, Name: "NDA declined (buyer)", Always: true,
			Description: "Sent to a buyer when the seller declines their signed NDA, so the confidential details stay hidden.",
			Variables:   marketVars(Variable{"Seller", "The seller's display name", "Priya Shah"}),
			Subject:     "{{.Seller}} didn't share the details of {{.Listing}}",
			Body: `Hi {{.Name}},

{{.Seller}} declined your NDA for {{.Listing}}, so its confidential details stay hidden from you.

You can still browse the public listing or message the seller:
{{.URL}}

The Sellbility team
`,
		},
	}...)
}
