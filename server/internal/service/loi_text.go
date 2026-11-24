package service

import (
	"strings"
	"time"
)

// LOITextVersion is the built-in letter of intent. A signed copy stores this
// version's wording, the way a signed NDA stores builtinNDA.
const LOITextVersion = 1

// LOITerms fills in the built-in letter of intent.
type LOITerms struct {
	BuyerName        string
	SellerName       string
	ProductName      string
	Reference        string
	Amount           string // formatted price
	Payment          string
	Assets           string
	DDDays           int
	ExclusivityDays  int
	TargetClose      string
	SupportDays      int
	Conditions       string
	GoverningLaw     string
	BuyerSignedName  string
	SellerSignedName string
	BuyerSignedOn    string
	SellerSignedOn   string
}

// LOIText renders the letter of intent. Empty signature names stay as placeholders
// until that party signs. The exclusivity and confidentiality clauses are the
// only binding parts.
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
	return strings.NewReplacer(
		"{{Buyer}}", blank(t.BuyerName, "the buyer"),
		"{{Seller}}", blank(t.SellerName, "the seller"),
		"{{Product}}", blank(t.ProductName, "the business"),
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

THIS LOI IS NON-BINDING, EXCEPT FOR THE EXCLUSIVITY AND CONFIDENTIALITY CLAUSES BELOW, WHICH ARE BINDING. It does not oblige either party to complete a purchase. A purchase happens only if both parties later sign a binding asset purchase agreement. Product Exit is a venue, not a party to this LOI.

1. Price. The proposed price is {{Amount}}, paid as {{Payment}}.

2. Assets included.
{{Assets}}

3. Due diligence. The Buyer has {{DDDays}} days after both parties sign this LOI to review the business (the "Due Diligence Period"). The Seller will cooperate with reasonable requests. The Buyer may walk away during that period.

4. Exclusivity (binding). For {{ExclusivityDays}} days after both parties sign this LOI (the "Exclusivity Period"), the Seller will not solicit, encourage, or accept an offer from anyone else to buy the business, and will not share the business with a new buyer for that purpose. This clause is binding.

5. Confidentiality (binding). Each party will keep the other's non-public information confidential and use it only to evaluate and negotiate this purchase, on the same terms as any non-disclosure agreement already signed for this listing. This clause is binding and lasts for two years.

6. Target close. The parties aim to sign a binding purchase agreement and close by {{TargetClose}}. That date is a target, not a promise.

7. Transition support. {{Support}}

8. Conditions. {{Conditions}}

9. Governing law. This LOI is governed by {{Law}}.

10. Signatures. Signing electronically has the same effect as signing on paper. This LOI takes effect when both parties have signed, and the text in effect is the text at that moment.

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

// AssetPurchaseText carries the signed LOI's terms into the asset purchase agreement.
func AssetPurchaseText(t LOITerms) string {
	assets := strings.TrimSpace(t.Assets)
	if assets == "" {
		assets = "(none listed)"
	}
	conditions := strings.TrimSpace(t.Conditions)
	if conditions == "" {
		conditions = "None."
	}
	support := "The seller does not owe transition support after closing."
	if t.SupportDays == 1 {
		support = "The seller will provide 1 day of transition support after closing."
	} else if t.SupportDays > 1 {
		support = "The seller will provide " + itoa(t.SupportDays) + " days of transition support after closing."
	}
	return strings.NewReplacer(
		"{{Product}}", blank(t.ProductName, "the business"),
		"{{Reference}}", blank(t.Reference, "[deal reference]"),
		"{{Amount}}", blank(t.Amount, "[price]"),
		"{{Payment}}", blank(t.Payment, "Cash at close"),
		"{{Assets}}", assets,
		"{{Support}}", support,
		"{{Conditions}}", conditions,
		"{{Law}}", blank(t.GoverningLaw, "[governing law]"),
		"{{TargetClose}}", blank(t.TargetClose, "[target close date]"),
	).Replace(`ASSET PURCHASE AGREEMENT

The Buyer and the Seller signed a letter of intent for {{Product}} (deal {{Reference}}). They have agreed to proceed. The binding purchase uses the terms below, which were carried from that letter of intent. This agreement is binding once both parties have signed it, together with the other agreements in this deal room.

Price: {{Amount}}
Payment: {{Payment}}
Assets included:
{{Assets}}
Transition support: {{Support}}
Conditions: {{Conditions}}
Governing law: {{Law}}
Target close: {{TargetClose}}

The letter of intent stays non-binding except for its exclusivity and confidentiality clauses. This purchase agreement replaces it as the binding contract for the sale. Product Exit is not a party to this agreement.`)
}

// FormatLOIDate renders a signature or close date in the LOI.
func FormatLOIDate(t time.Time) string {
	return t.UTC().Format("January 2, 2006")
}
