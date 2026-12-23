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
	DealAgreementsReissued    = "deal_agreements_reissued"
	DealAgreementsUpdated     = "deal_agreements_updated"
	DealFunded                = "deal_funded"
	DealMessage               = "deal_message"
	DealHandoverItemSent      = "deal_handover_item_sent"
	DealHandoverItemConfirmed = "deal_handover_item_confirmed"
	DealInspectionStarted     = "deal_inspection_started"
	DealCompleted             = "deal_completed"
	SaleVisibilityAsk         = "sale_visibility_ask"
	DealCancelled             = "deal_cancelled"
	DealRefunded              = "deal_refunded"
	DealEarnoutWaiting        = "deal_earnout_waiting"
	DealDisputeOpened         = "deal_dispute_opened"
	NewMessage                = "new_message"
	NDADeclined               = "nda_declined"
	ProofOfFundsExpiring      = "proof_of_funds_expiring"
	LOIOpened                 = "loi_opened"
	LOIUpdated                = "loi_updated"
	LOISignatureNeeded        = "loi_signature_needed"
	LOIExecuted               = "loi_executed"
	LOIProceedRequested       = "loi_proceed_requested"
	LOIProceeded              = "loi_proceeded"
	OfferPaused               = "offer_paused"
	ExclusivityProposed       = "exclusivity_proposed"
	ExclusivityExtended       = "exclusivity_extended"
	ExclusivityEnding         = "exclusivity_ending"
	ExclusivityEnded          = "exclusivity_ended"
)

// marketVars is the placeholder list for a market email: the recipient, the
// listing, the email's own values, then the link.
func marketVars(extra ...Variable) []Variable {
	out := []Variable{
		{"Name", "The recipient's display name", "Alex Rivera"},
		{"Listing", "The listing's name, or \"Confidential listing\" while its NDA hides it from the recipient", "Acme Analytics"},
	}
	out = append(out, extra...)
	return append(out, Variable{"URL", "Link to the right page on Product Exit", "https://productexit.example/deals/123"})
}

var (
	vAmount = Variable{"Amount", "The amount, in the listing's currency", "$12,500"}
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
			{"URL", "Link to the buyer profile", "https://productexit.example/account/buyer-profile"},
		},
		Subject: "Your proof of funds expires on {{.Date}}",
		Body: `Hi {{.Name}},

Your proof of funds ({{.Tier}}) expires on {{.Date}}. After that, sellers who require verified funds won't see the badge on your offers.

Upload a new bank or brokerage statement to keep it:
{{.URL}}

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
`,
		},
		{
			Key: DealAgreementsReissued, Name: "Deal agreements need signing again (deal)", Always: true,
			Description: "Sent to the buyer and the seller when signatures made on agreements with no text are removed. Always sent.",
			Variables:   marketVars(Variable{"Other", "The other party's display name", "Marcus Lee"}),
			Subject:     "Please sign your agreements for {{.Listing}} again",
			Body: `Hi {{.Name}},

Some signatures on your deal with {{.Other}} for {{.Listing}} were recorded before the agreement had any text. Those signatures have been removed. The agreement text is now in the deal room: read it and sign before the deal goes any further.

Open the deal room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: DealAgreementsUpdated, Name: "Deal agreement wording updated (deal)", Always: true,
			Description: "Sent to the buyer and the seller when Product Exit rewrites agreements neither has signed from updated templates. Always sent.",
			Variables:   marketVars(Variable{"Other", "The other party's display name", "Marcus Lee"}),
			Subject:     "Agreement wording updated for {{.Listing}}",
			Body: `Hi {{.Name}},

Product Exit updated the wording of the agreements for your deal with {{.Other}} for {{.Listing}}. Only agreements nobody had signed were changed; anything already signed stays exactly as it was. Read the new text in the deal room before you sign.

Open the deal room:
{{.URL}}

The Product Exit team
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

The Product Exit team
`,
		},
		{
			Key: DealMessage, Name: "Deal room message (deal)", Category: CategoryDeals,
			Description: "Sent to the other party when someone writes in the deal room, at most once an hour. The message itself isn't included.",
			Variables:   marketVars(Variable{"Other", "The other party's display name", "Marcus Reyes"}),
			Subject:     "New message in your {{.Listing}} deal",
			Body: `Hi {{.Name}},

{{.Other}} wrote to you in the deal room for {{.Listing}}.

Read it and reply:
{{.URL}}

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
`,
		},
		{
			Key: SaleVisibilityAsk, Name: "Sale shown on Recently sold? (deal)", Category: CategoryDeals,
			Description: "Sent to the seller when a deal completes, asking how the sale should appear on Recently sold.",
			Variables:   marketVars(),
			Subject:     "Show {{.Listing}} on Recently sold?",
			Body: `Hi {{.Name}},

The deal for {{.Listing}} is complete. Choose how the sale appears on Recently sold: with your name and price, anonymously (category, price range and multiple only, the default), or not at all.

Make your choice in the deal room:
{{.URL}}

The Product Exit team`,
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

The Product Exit team
`,
		},
		{
			Key: DealEarnoutWaiting, Name: "Earnout waiting for figures (deal)", Always: true,
			Description: "Sent once per measurement to the buyer and the seller when an earnout can't be measured a week after its date, because Product Exit has no revenue figures for part of the period. Always sent.",
			Variables:   marketVars(Variable{"Date", "The measurement date", "8 December 2026"}),
			Subject:     "{{.Listing}}: the earnout is waiting for revenue figures",
			Body: `Hi {{.Name}},

The earnout for {{.Listing}} was due to be measured on {{.Date}}, but Product Exit has no revenue figures for part of that period.

It will be measured once the figures are in. The buyer can connect the payment provider the business uses now, in the Studio. If that isn't possible, agree the payment between you.

Details are in the deal room:
{{.URL}}

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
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

The Product Exit team
`,
		},
	}...)
}

func init() {
	defs = append(defs, []Def{
		{
			Key: LOIOpened, Name: "Letter of intent opened", Always: true,
			Description: "Sent to the other party when an accepted offer opens a letter of intent instead of binding agreements.",
			Variables:   marketVars(vAmount, vNext),
			Subject:     "Letter of intent opened for {{.Listing}}",
			Body: `Hi {{.Name}},

An offer of {{.Amount}} for {{.Listing}} was accepted. The next step is a non-binding letter of intent.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: LOIUpdated, Name: "Letter of intent updated", Category: CategoryDeals,
			Description: "Sent when a draft letter of intent changes, which clears both signatures.",
			Variables:   marketVars(vNext),
			Subject:     "The letter of intent for {{.Listing}} was updated",
			Body: `Hi {{.Name}},

The letter of intent for {{.Listing}} was edited, so both signatures were cleared.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: LOISignatureNeeded, Name: "Letter of intent needs a signature", Category: CategoryDeals,
			Description: "Sent when one party has signed the letter of intent and the other has not.",
			Variables:   marketVars(vNext),
			Subject:     "Sign the letter of intent for {{.Listing}}",
			Body: `Hi {{.Name}},

The other party signed the letter of intent for {{.Listing}}.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: LOIExecuted, Name: "Letter of intent signed", Always: true,
			Description: "Sent to both parties when the letter of intent is fully signed and due diligence starts.",
			Variables:   marketVars(vNext),
			Subject:     "The letter of intent for {{.Listing}} is signed",
			Body: `Hi {{.Name}},

Both parties signed the letter of intent for {{.Listing}}. Due diligence and exclusivity have started. The letter is non-binding except for exclusivity and confidentiality.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: LOIProceedRequested, Name: "Proceed to purchase agreement", Category: CategoryDeals,
			Description: "Sent to the seller when the buyer wants to leave due diligence for the purchase agreements.",
			Variables:   marketVars(vNext),
			Subject:     "{{.Listing}}: the buyer wants to proceed",
			Body: `Hi {{.Name}},

The buyer finished due diligence on {{.Listing}} and wants to sign the purchase agreements.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: LOIProceeded, Name: "Purchase agreements ready", Always: true,
			Description: "Sent to both parties when the seller confirms and the letter of intent's terms move into the purchase agreements.",
			Variables:   marketVars(vNext),
			Subject:     "Purchase agreements are ready for {{.Listing}}",
			Body: `Hi {{.Name}},

The letter of intent's terms for {{.Listing}} were carried into the asset purchase agreement. Those agreements are ready to sign.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: OfferPaused, Name: "Offer paused for exclusivity", Always: true,
			Description: "Sent to other buyers when the seller enters exclusive talks, so their offers pause instead of being declined.",
			Variables:   marketVars(vAmount),
			Subject:     "The seller of {{.Listing}} is in exclusive talks",
			Body: `Hi {{.Name}},

The seller is in exclusive talks on {{.Listing}}. Your {{.Amount}} offer is paused, and its expiry is frozen, until those talks end.

The listing:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ExclusivityProposed, Name: "Exclusivity extension proposed", Category: CategoryDeals,
			Description: "Sent when one party proposes to extend exclusivity and the other needs to sign.",
			Variables:   marketVars(Variable{"Date", "The proposed new end date", "January 20, 2027"}, vNext),
			Subject:     "Extend exclusivity on {{.Listing}}?",
			Body: `Hi {{.Name}},

The other party wants exclusivity on {{.Listing}} to run until {{.Date}}. It changes only if you sign too.

{{.Next}}
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ExclusivityExtended, Name: "Exclusivity extended", Category: CategoryDeals,
			Description: "Sent to both parties when they both sign an amendment extending exclusivity.",
			Variables:   marketVars(Variable{"Date", "The new end date", "January 20, 2027"}),
			Subject:     "Exclusivity on {{.Listing}} now ends {{.Date}}",
			Body: `Hi {{.Name}},

Both parties signed an amendment. Exclusivity on {{.Listing}} now ends on {{.Date}}.

The deal room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ExclusivityEnding, Name: "Exclusivity ending", Category: CategoryDeals,
			Description: "Sent to both parties three days before exclusivity ends, if they have not moved to a purchase agreement.",
			Variables:   marketVars(Variable{"Date", "The date exclusivity ends", "January 20, 2027"}),
			Subject:     "Exclusivity on {{.Listing}} ends on {{.Date}}",
			Body: `Hi {{.Name}},

Exclusivity on {{.Listing}} ends on {{.Date}}. Proceed to the purchase agreement before then, or it ends and the seller may relist.

The deal room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: ExclusivityEnded, Name: "Exclusivity ended", Category: CategoryDeals,
			Description: "Sent to both parties when exclusivity ends without a purchase agreement. The seller may then relist.",
			Variables:   marketVars(Variable{"Date", "The date exclusivity ended", "January 20, 2027"}),
			Subject:     "Exclusivity on {{.Listing}} has ended",
			Body: `Hi {{.Name}},

Exclusivity on {{.Listing}} ended on {{.Date}}. The seller may relist without the buyer's consent. The deal stays open until someone walks away or you proceed.

The deal room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: DDQuestionAsked, Name: "Diligence question asked", Category: CategoryDeals,
			Description: "Sent to a seller when the buyer in due diligence asks a question. Skipped if they turned off deal emails.",
			Variables:   marketVars(Variable{"Text", "The question, shortened", "Can you share the last twelve months of churn?"}),
			Subject:     "New diligence question on {{.Listing}}",
			Body: `Hi {{.Name}},

A buyer asked a due-diligence question about {{.Listing}}:

{{.Text}}

Answer it in the data room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: DDQuestionAnswered, Name: "Diligence question answered", Category: CategoryDeals,
			Description: "Sent to a buyer when the seller answers their due-diligence question. Skipped if they turned off deal emails.",
			Variables:   marketVars(Variable{"Text", "The answer, shortened", "The export is in Financials."}),
			Subject:     "Your diligence question on {{.Listing}} was answered",
			Body: `Hi {{.Name}},

The seller answered your question about {{.Listing}}:

{{.Text}}

Read it in the data room:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: DDQuestionClosed, Name: "Diligence question closed", Category: CategoryDeals,
			Description: "Sent to the other party when a due-diligence question is closed. Skipped if they turned off deal emails.",
			Variables:   marketVars(Variable{"Text", "The question, shortened", "Can you share the last twelve months of churn?"}),
			Subject:     "A diligence question on {{.Listing}} was closed",
			Body: `Hi {{.Name}},

A due-diligence question about {{.Listing}} was closed:

{{.Text}}

The data room:
{{.URL}}

The Product Exit team
`,
		},
	}...)
}
