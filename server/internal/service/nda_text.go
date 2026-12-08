package service

import (
	"strings"
)

// NDAParties fills in the built-in NDA.
type NDAParties struct {
	Discloser  string // the seller's display name
	Recipient  string // the name the buyer signs with
	ListingID  string
	ListingURL string
	Date       string // e.g. "November 23, 2026"
}

// Placeholders shown in the template before anyone signs.
const (
	ndaRecipientPlaceholder = "[Your full legal name]"
	ndaDatePlaceholder      = "[Date you sign]"
)

// builtinNDA is Product Exit's standard one-way NDA. The seller discloses; the
// buyer receives. Product Exit is a venue, not a party.
const builtinNDA = `NON-DISCLOSURE AGREEMENT

This Non-Disclosure Agreement (the "Agreement") is made on {{Date}} between:

  Disclosing Party: {{Discloser}}, the seller of the business offered on Product Exit under listing {{ListingID}} ({{ListingURL}}) (the "Business"); and
  Receiving Party: {{Recipient}}, a prospective buyer.

1. Purpose. The Receiving Party wants to evaluate a possible purchase of the Business (the "Purpose"). To allow this, the Disclosing Party may share Confidential Information.

2. Confidential Information. "Confidential Information" means all non-public information about the Business that the Disclosing Party or Product Exit on its behalf makes available, in any form, including the Business's name, domain, brand, website, source code, technology, customers, revenue, costs, metrics, suppliers, and plans, and the fact that the Business is for sale. It does not include information that (a) is or becomes public through no fault of the Receiving Party, (b) the Receiving Party already lawfully knew without a duty of confidence, (c) the Receiving Party lawfully receives from a third party without a duty of confidence, or (d) the Receiving Party develops independently without using the Confidential Information.

3. Obligations. The Receiving Party will:
   (a) use the Confidential Information only for the Purpose;
   (b) not disclose it to anyone except its own advisers, financing sources and employees who need to know it for the Purpose and are bound by duties of confidentiality at least as strict as these, and the Receiving Party is responsible for their compliance;
   (c) protect it with at least reasonable care;
   (d) not contact the Business's customers, employees, contractors or suppliers about the Business without the Disclosing Party's written consent; and
   (e) not use it to build, market or support a product that competes with the Business.

4. Required disclosure. If the law or a court requires the Receiving Party to disclose Confidential Information, it may do so after giving the Disclosing Party prompt notice (where lawful) so that the Disclosing Party can seek protection, and it will disclose only what is required.

5. Return or destruction. On the Disclosing Party's request, or if the Receiving Party stops pursuing the Purpose, the Receiving Party will promptly delete or destroy the Confidential Information, except copies kept by automatic backup or required by law, which stay subject to this Agreement.

6. No obligation or warranty. Nothing in this Agreement obliges either party to complete a transaction. Confidential Information is provided "as is". Any warranties about the Business will be only those in a signed purchase agreement.

7. No license. All Confidential Information remains the property of the Disclosing Party. No license or other right is granted except as stated here.

8. Term. This Agreement starts on the date above. The Receiving Party's obligations last for two (2) years after the last disclosure of Confidential Information, and for trade secrets, for as long as they remain trade secrets under applicable law.

9. Remedies. Unauthorized use or disclosure may cause irreparable harm, so the Disclosing Party may seek injunctive relief in addition to any other remedy available to it.

10. Governing law and jurisdiction. This Agreement, and any dispute or claim arising out of or in connection with it (including non-contractual disputes or claims), is governed by the law of the place where the Disclosing Party resides or, if the Disclosing Party is a company or other organisation, where it has its principal place of business. The courts of that place have jurisdiction over any such dispute, and each party submits to them. The Disclosing Party may also seek injunctive or other urgent relief in any court that has jurisdiction over the Receiving Party or where a breach occurs.

11. General. This Agreement is the parties' entire agreement on its subject and may be changed only in writing signed by both parties. If any provision is unenforceable, the rest remains in effect. The Receiving Party may not transfer this Agreement without the Disclosing Party's written consent; the Disclosing Party may transfer it to a buyer of the Business. Product Exit is not a party to this Agreement and has no liability under it. Signing electronically has the same effect as signing on paper.

Signed electronically on Product Exit by the Receiving Party:

  Name: {{Recipient}}
  Date: {{Date}}
`

// BuiltinNDAText fills in the built-in NDA. Empty Recipient or Date show placeholders.
func BuiltinNDAText(p NDAParties) string {
	if strings.TrimSpace(p.Recipient) == "" {
		p.Recipient = ndaRecipientPlaceholder
	}
	if strings.TrimSpace(p.Date) == "" {
		p.Date = ndaDatePlaceholder
	}
	return strings.NewReplacer(
		"{{Date}}", p.Date,
		"{{Discloser}}", p.Discloser,
		"{{Recipient}}", p.Recipient,
		"{{ListingID}}", p.ListingID,
		"{{ListingURL}}", p.ListingURL,
	).Replace(builtinNDA)
}

// customNDARecord is stored and emailed with a signature on a seller's own NDA.
func customNDARecord(p NDAParties, filename, sha256 string) string {
	return "NON-DISCLOSURE AGREEMENT (seller's own document)\n\n" +
		"The Receiving Party, " + p.Recipient + ", signed the non-disclosure agreement provided by " + p.Discloser +
		" for the business offered on Product Exit under listing " + p.ListingID + " (" + p.ListingURL + ").\n\n" +
		"  Document: " + filename + "\n" +
		"  SHA-256: " + sha256 + "\n\n" +
		"The document's terms govern. Signing electronically has the same effect as signing on paper. " +
		"Product Exit is not a party to the agreement.\n\n" +
		"Signed electronically on Product Exit by the Receiving Party:\n\n" +
		"  Name: " + p.Recipient + "\n" +
		"  Date: " + p.Date + "\n"
}
