package service

import (
	"strings"
	"time"
)

// LOITextVersion is the built-in letter of intent. A signed copy stores this
// version's wording, the way a signed NDA stores builtinNDA.
const LOITextVersion = 2

// LOITerms fills in the built-in letter of intent.
type LOITerms struct {
	// AssetType is what is sold; only a social channel changes the wording.
	AssetType       string
	BuyerName       string
	SellerName      string
	ProductName     string
	Reference       string
	Amount          string // formatted price
	Payment         string
	Assets          string
	DDDays          int
	ExclusivityDays int
	TargetClose     string
	SupportDays     int
	Conditions      string
	GoverningLaw    string
	// FeeWaived is set when Product Exit charges no success fee on this deal.
	FeeWaived        bool
	BuyerSignedName  string
	SellerSignedName string
	BuyerSignedOn    string
	SellerSignedOn   string
}

// LOIText renders the letter of intent. Empty signature names stay as placeholders
// until that party signs. Exclusivity, confidentiality, costs, ending the
// letter, governing law and signatures are binding; the commercial terms are
// not. The governing law is the parties' own choice ("[governing law]" until
// they set it), so the letter has no blank for counsel.
func LOIText(t LOITerms) string {
	assets := strings.TrimSpace(t.Assets)
	if assets == "" {
		assets = "(none listed)"
	}
	conditions := strings.TrimSpace(t.Conditions)
	if conditions == "" {
		conditions = "None."
	}
	law := strings.TrimSpace(t.GoverningLaw)
	if law == "" {
		law = "[governing law]"
	}
	closeOn := strings.TrimSpace(t.TargetClose)
	if closeOn == "" {
		closeOn = "[target close date]"
	}
	buyer, buyerOn := signatureLine(t.BuyerSignedName, t.BuyerSignedOn)
	seller, sellerOn := signatureLine(t.SellerSignedName, t.SellerSignedOn)
	support := "The seller does not owe transition support after closing."
	if t.SupportDays == 1 {
		support = "The seller will provide 1 day of transition support after closing."
	} else if t.SupportDays > 1 {
		support = "The seller will provide " + itoa(t.SupportDays) + " days of transition support after closing."
	}
	// A lawyer must review the channel wording, like the rest of the letter.
	product := blank(t.ProductName, "the business")
	if isChannel(t.AssetType) {
		product += ` (a YouTube channel, called "the business" in this LOI)`
		assets += "\nThe channel is transferred by making the Buyer the primary owner of its Brand Account, which YouTube allows only after the Buyer has been an owner for 7 days. The Seller's AdSense account is not included."
	}
	fee := "If the sale completes, the Seller pays Product Exit's success fee as set out in Product Exit's fees page."
	if t.FeeWaived {
		fee = "Product Exit has waived its success fee on this sale."
	}
	return strings.NewReplacer(
		"{{Fee}}", fee,
		"{{Buyer}}", blank(t.BuyerName, "the buyer"),
		"{{Seller}}", blank(t.SellerName, "the seller"),
		"{{Product}}", product,
		"{{Reference}}", blank(t.Reference, "[deal reference]"),
		"{{Amount}}", blank(t.Amount, "[price]"),
		"{{Payment}}", blank(t.Payment, "Cash at close"),
		"{{Assets}}", assets,
		"{{DDDays}}", itoa(t.DDDays),
		"{{ExclusivityDays}}", itoa(t.ExclusivityDays),
		"{{TargetClose}}", closeOn,
		"{{Support}}", support,
		"{{Conditions}}", conditions,
		"{{Law}}", law,
		"{{BuyerSigned}}", buyer,
		"{{BuyerOn}}", buyerOn,
		"{{SellerSigned}}", seller,
		"{{SellerOn}}", sellerOn,
		"{{Version}}", itoa(LOITextVersion),
	).Replace(loiTemplate)
}

const loiTemplate = `LETTER OF INTENT (version {{Version}})

This letter of intent ("LOI") is between {{Buyer}} (the "Buyer") and {{Seller}} (the "Seller") for the purchase of {{Product}} through Product Exit, deal {{Reference}}.

THIS LOI IS NOT BINDING, EXCEPT FOR CLAUSES 4 (EXCLUSIVITY), 5 (CONFIDENTIALITY), 9 (COSTS), 10 (ENDING THIS LOI), 11 (GOVERNING LAW AND DISPUTES) AND 12 (SIGNATURES), WHICH ARE BINDING. It does not oblige either party to complete a purchase or to keep negotiating. A purchase happens only if both parties later sign the binding purchase agreements in the deal room. Product Exit is a venue, not a party to this LOI.

1. Price. The proposed price is {{Amount}}, paid as {{Payment}}. Money paid at close is paid into escrow with Escrow.com and released to the Seller on Escrow.com's terms.

2. Assets included.
{{Assets}}

3. Due diligence. The Buyer has {{DDDays}} days after both parties sign this LOI to review the business (the "Due Diligence Period"). The Seller will give the Buyer reasonable access to information about the business, through the deal room and its data room, and answer reasonable questions. The Buyer may walk away at any time during that period.

4. Exclusivity (binding). For {{ExclusivityDays}} days after both parties sign this LOI, or until a later date both parties sign in an amendment (the "Exclusivity Period"), the Seller will not, directly or through anyone else, solicit, encourage, negotiate or accept an offer from anyone else to buy the business or a material part of it, and will not share non-public information about the business with another prospective buyer. Offers that were pending when this LOI was signed stay paused. The Exclusivity Period ends early if the Buyer walks away, or if both parties sign the purchase agreements. If the Seller walks away before it ends, the Seller remains bound by this clause until the Exclusivity Period ends.

5. Confidentiality (binding). Each party will keep the existence and terms of this LOI, and the other's non-public information, confidential, and use that information only to evaluate and negotiate this purchase, on terms at least as protective as any non-disclosure agreement already signed for this listing, which also continues. Each party may share it with its own advisers and financing sources who need it and are bound by confidentiality, or as the law requires. This clause lasts for two years after this LOI ends.

6. Target close. The parties aim to sign the binding purchase agreements and close by {{TargetClose}}. That date is a target, not a promise.

7. Transition support. {{Support}}

8. Conditions. {{Conditions}}

9. Costs (binding). Each party pays its own costs of evaluating and negotiating this purchase, including its advisers. {{Fee}}

10. Ending this LOI (binding). Either party may end this LOI at any time by walking away in the deal room. Clause 4 then applies as it says, and clauses 5, 9, 11 and 12 continue. Neither party is liable to the other for ending this LOI or for not reaching a binding agreement, except for a breach of a binding clause.

11. Governing law and disputes (binding). Governing law: {{Law}}. This LOI is governed by that law. The courts of that place decide any dispute about it and each party submits to them, but either party may ask any competent court for urgent relief, such as an injunction, to enforce clause 4 or 5.

12. Signatures (binding). Signing electronically has the same effect as signing on paper. This LOI takes effect when both parties have signed, and the text in effect is the text at that moment. A change to it is valid only in an amendment both parties sign in the deal room.

Buyer: {{BuyerSigned}}
Date: {{BuyerOn}}

Seller: {{SellerSigned}}
Date: {{SellerOn}}
`

func signatureLine(name, on string) (string, string) {
	if strings.TrimSpace(name) == "" {
		return "[signature]", "[date]"
	}
	if strings.TrimSpace(on) == "" {
		on = "[date]"
	}
	return name, on
}

func blank(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// AmendmentText is the exclusivity extension both parties sign.
func AmendmentText(product, reference, buyer, seller, newEnd, proposerName, otherName string) string {
	return strings.NewReplacer(
		"{{Product}}", blank(product, "the business"),
		"{{Reference}}", blank(reference, "[deal reference]"),
		"{{Buyer}}", blank(buyer, "the buyer"),
		"{{Seller}}", blank(seller, "the seller"),
		"{{End}}", blank(newEnd, "[new end date]"),
		"{{Proposer}}", blank(proposerName, "[signature]"),
		"{{Other}}", blank(otherName, "[signature]"),
	).Replace(`EXCLUSIVITY AMENDMENT

This amendment is to the letter of intent for {{Product}}, deal {{Reference}}, between {{Buyer}} and {{Seller}}.

The parties agree that the binding exclusivity clause now ends on {{End}}. Every other term of the letter of intent is unchanged. This amendment is binding once both parties have signed it. Signing electronically has the same effect as signing on paper. Product Exit is not a party to it.

Proposed and signed by: {{Proposer}}
Signed by: {{Other}}
`)
}

// FormatLOIDate renders a signature or close date in the LOI.
func FormatLOIDate(t time.Time) string {
	return t.UTC().Format("January 2, 2006")
}
