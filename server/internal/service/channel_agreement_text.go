package service

import (
	"fmt"

	"github.com/productexit/productexit/server/internal/models"
)

// The deal agreements for a social media channel (models.AssetSocialChannel;
// YouTube is the only platform so far). They share the head, tail and general
// clauses of agreement_text.go and replace the wording that only fits
// software. Like those, they are complete drafts written WITHOUT COUNSEL: a
// lawyer must review them, above all the channel terms, before
// platform_settings.channel_listings_enabled is turned on. The same rule
// applies: never leave a blank for counsel.

// channelInviteDays is how long the Seller has to invite the Buyer to the Brand
// Account after funding, so YouTube's wait fits in handoverDeadlineDays.
const channelInviteDays = 3

// channelPassOnDays is how long a party has to pass on revenue that belongs to the other.
const channelPassOnDays = 14

func isChannel(assetType string) bool { return assetType == models.AssetSocialChannel }

// channelTermsClause is the "Channel terms" section of the purchase agreement.
func channelTermsClause() string {
	return fmt.Sprintf(`Channel terms
In this agreement, "YouTube" includes Google, and "primary owner" means the primary owner of the Brand Account the channel belongs to.
1. How the channel is transferred. The channel is transferred by making the Buyer the primary owner. If the channel is not on a Brand Account yet, the Seller first moves it to one without losing its videos, subscribers or address. Within %[1]s after escrow is funded the Seller invites the Buyer to the Brand Account as an owner, and the Buyer accepts the invitation promptly. YouTube makes a new owner wait 7 days before they can become the primary owner. As soon as that wait ends, the Seller makes the Buyer the primary owner. Each party keeps its own Google account in good standing and secure, completes any check YouTube asks for, and does nothing that would restart or lengthen the wait. The Buyer confirms the transfer in the deal room only once it is the primary owner.
2. Keeping the channel as it is. From signing until the Buyer is the primary owner, the Seller keeps the channel running as before and, without the Buyer's written consent, does not delete, hide, make private or materially change any video, playlist, name, handle, branding or setting, add an owner or manager, or do anything likely to cause a strike or a loss of monetization. From then until completion, the Buyer in turn does nothing to the channel that could not be undone if it had to be given back.
3. Removing access. Once the Buyer is the primary owner, the Seller removes its own access and that of every other owner, manager, editor, agency and connected app, except anyone the Buyer asks in writing to keep.
4. AdSense and monetization. The Seller's AdSense account is not part of the sale and cannot be transferred. The Buyer links its own AdSense account. YouTube decides whether the channel is or stays monetized under the Buyer, and may review it again after the transfer.
5. Revenue before and after. Whatever this agreement says about when ownership passes, revenue the channel earns before the Buyer becomes the primary owner belongs to the Seller, and revenue it earns from then on belongs to the Buyer, whenever it is paid and whoever's account it is paid to. A party that receives revenue belonging to the other passes it on within %[2]s after receiving it, less any tax withheld or payment charge on it, with a copy of the YouTube or AdSense report that shows it. YouTube Analytics and AdSense reports decide which period revenue belongs to.
6. If the sale does not complete. If the deal is cancelled, or the escrowed money is returned to the Buyer, after the Buyer was added to the Brand Account, the Buyer makes the Seller the primary owner again as soon as YouTube allows, removes its own access, and passes on the revenue the channel earned meanwhile, which then belongs to the Seller.
7. Channel warranties. As part of the Seller's warranties, the Seller also warrants to the Buyer that, on the date it signs this agreement and at completion, except as disclosed in the listing or in writing in the deal room:
(i) it owns, or holds a licence that lets the channel keep using and earning from, everything in the channel's videos and branding, including footage, images, scripts, voices, fonts and software output, and each licence can pass to the Buyer or stays valid for videos already published;
(ii) it holds the rights to all music and sound in the videos, and no video's revenue is claimed by or shared with someone else;
(iii) everyone who appears in, voices or helped to make the videos has agreed to this use of their work, voice and likeness, and has been paid;
(iv) no material part of the channel is reused from others or repetitive in the sense of YouTube's monetization policies, and any content made or altered with artificial intelligence has been disclosed to the Buyer, and labelled on YouTube where YouTube requires it;
(v) the channel has no copyright or Community Guidelines strike in force, and the Seller has told the Buyer of every past strike, restriction, removed video and appeal it knows of;
(vi) the monetization status in the listing is correct, and monetization has not been refused, limited or suspended;
(vii) no subscribers, views, likes, comments or watch time were bought, exchanged or generated artificially by the Seller or by anyone acting for it;
(viii) the revenue, profit, subscriber and view figures it gave come from the channel's own YouTube and AdSense reports, cover only this channel, and are complete for the periods stated; and
(ix) it knows of no pending or threatened enforcement by YouTube against the channel or an account linked to it.
8. YouTube's terms and decisions. The channel, and its transfer, are subject to YouTube's terms and policies, which can change. YouTube is not a party to this agreement. Neither party can guarantee what YouTube decides in the future, including on the transfer, monetization, recommendations, strikes or the channel staying available, and a decision made after completion is not by itself a breach by the Seller. This does not limit the Seller's liability where the decision results from something the Seller's warranties cover or from the Seller's own acts.
`, plural(channelInviteDays, "day"), plural(channelPassOnDays, "day"))
}

// channelVerificationClause says what Product Exit's checks of a channel are and are not.
const channelVerificationClause = `Product Exit's checks
Badges on Product Exit (for example a verified identity) are checks Product Exit ran at a point in time with the access it was given. Where the listing says that Product Exit's staff reviewed the channel's revenue, a person looked at documents the Seller supplied, on the date shown. That is a limited check: it is not verified revenue, and it does not confirm that the documents are genuine or complete. None of these are warranties by Product Exit, and they do not limit or replace the Seller's warranties in this agreement.
`

func channelPurchaseText(t AgreementTerms) string {
	return agreementHead("ASSET PURCHASE AGREEMENT", t) + fmt.Sprintf(`
Sale
The Seller sells to the Buyer, and the Buyer buys from the Seller, the channel named above and the assets listed below, free of any security interest, lien or other right of a third party apart from YouTube's own terms.

Assets included
%s

Handover checklist
%s

%s
Excluded assets
Unless the parties agree otherwise in writing (for example in the letter of intent's conditions or a document both sign in the deal room), the sale does not include: the Seller's AdSense account, cash and bank accounts; amounts YouTube, sponsors or others owe for periods before the Buyer becomes the primary owner; the Seller's tax records and refunds; the Seller's other channels, businesses and personal accounts, including its personal Google account; and anything not listed under "Assets included" or on the handover checklist.

Liabilities
The Buyer takes on only the obligations that arise after completion under the sponsorship, licence and other contracts and accounts transferred to it. The Seller tells the Buyer in the deal room, before signing, of every sponsorship or promise to viewers or channel members that is still to be carried out. Every other liability of the Seller or of the channel that arises from anything before completion stays with the Seller, including taxes, debts, revenue YouTube takes back for earlier periods, and claims by contributors, contractors, sponsors, rights holders or anyone else.

%s
%s
%s%s
Related agreements
The IP assignment, transition services, and non-compete and post-sale support agreements in this deal are part of the same sale.

Seller's warranties
The Seller warrants to the Buyer that, on the date it signs this agreement and at completion:
(a) it has full power and authority to sign and perform this agreement and, if it is a company, it is validly existing and has taken every approval this needs;
(b) it alone controls the channel and is the sole owner of the other assets, and can transfer them as this agreement says, free of any security interest, lien, licence or other right of a third party, other than YouTube's own terms and licences disclosed in writing in the deal room;
(c) the information it gave in the listing, the data room and its answers to the Buyer's questions, including revenue, cost, subscriber and view figures, was true and accurate in all material respects and not misleading when given;
(d) it has received no claim, complaint, demand or notice from a rights holder, sponsor, contributor, platform, regulator or anyone else that could materially affect the channel or the assets, and knows of none that is threatened, except as disclosed in the listing or in writing in the deal room;
(e) as far as it is aware, the channel has been run in compliance in all material respects with the laws that apply to it, including those on advertising disclosure and on content for children, and with YouTube's terms;
(f) it has paid, or will pay when due, every tax that relates to the channel for periods before completion; and
(g) it has disclosed in the deal room every contract, licence, account and service the channel depends on that cannot be transferred to the Buyer.
The channel warranties in the Channel terms are also part of the Seller's warranties.

%s
%s
%s
%s`, blank(t.Assets, "(none listed)"), bullets(t.HandoverItems), channelTermsClause(), paymentClauses(t), inspectionClause(t),
		completionClause("assets"), letterClauses(t), buyerWarranties(), disclosureClause, channelVerificationClause,
		liabilityClauses("any liability that stays with the Seller under this agreement",
			`the warranties in (a), (b) and (f) under "Seller's warranties"`)) +
		agreementTail(t)
}

func channelIPAssignmentText(t AgreementTerms) string {
	return agreementHead("INTELLECTUAL PROPERTY ASSIGNMENT", t) + fmt.Sprintf(`
Assignment
In return for the price of %s under the asset purchase agreement for this deal, the Seller assigns to the Buyer, with full title guarantee where the governing law recognises it, all of the Seller's right, title and interest in the intellectual property used in the channel, including its videos, sound recordings, footage, scripts, thumbnails, artwork, project and source files, descriptions, channel name and handle, logos, trademarks, domain names and copyrights, together with all goodwill attached to them and the right to sue for past infringement.

Assets of the channel
%s

When it takes effect
The assignment takes effect at completion of the sale, when Escrow.com releases the escrowed price to the Seller. Until then the Seller allows the Buyer to keep the videos available on the channel from the time the Buyer becomes the primary owner of its Brand Account. The assignment does not take effect if the deal is cancelled or the escrowed money is returned to the Buyer.

Third-party material
Music, stock footage, images, fonts, voices and other third-party material stay subject to their own licences, and the channel, its name and its handle stay subject to YouTube's terms. The Seller passes on the rights the Seller holds in third-party material, to the extent the licence allows, and gives the Buyer a copy or record of each licence.

Rights the Seller keeps
Unless the parties agree otherwise in writing in the deal room, the Seller keeps no rights in the intellectual property assigned, except:
(a) its general skills, knowledge and experience; and
(b) templates, tools and other material that the Seller owned before the channel, also uses outside it, and has identified in writing in the deal room before signing. The Seller grants the Buyer a perpetual, irrevocable, worldwide, royalty-free, non-exclusive licence to use, copy, change and sublicense that material as part of the channel and its successors.
After completion the Seller will not use the channel's name, handle, logos or domain names, or anything confusingly similar to them, or publish the channel's videos elsewhere.

Contributors
The Seller confirms that every employee, contractor, editor, writer, performer, voice artist and co-owner who created material used in the channel has assigned their rights in it to the Seller, or has licensed them as this agreement needs, or will do so before completion, and has waived any moral rights in it to the extent the law allows. If any has not, the Seller will obtain that assignment, licence and waiver at its own cost as soon as possible, and until then holds those rights for the Buyer.

Transfer steps
The Seller will transfer the channel as the Channel terms of the asset purchase agreement say, and each other file, domain name and account listed on the handover checklist into the Buyer's control. The Seller will sign any further document, and take any reasonable step, needed to record the Buyer as the owner, including with trademark registries, and to help the Buyer answer a copyright claim about a video published before completion.

Warranties of ownership
The Seller warrants to the Buyer that, on the date it signs this agreement and at completion:
(a) it is the sole owner of the intellectual property assigned, other than third-party material, and has the right to assign it;
(b) it has not granted any licence, option, security interest or other right over it, other than the licence YouTube's terms require and any disclosed in writing in the deal room;
(c) as far as it is aware, the channel and that intellectual property do not infringe anyone else's rights, and nobody is infringing them;
(d) it has received no claim that the intellectual property infringes anyone's rights or is invalid, except as disclosed in the listing or in writing in the deal room; and
(e) it has complied with the licences of the third-party material in the channel.
The disclosure, survival and limits on liability in the asset purchase agreement for this deal apply to these warranties as if they were set out in it, and the warranties in (a) and (b) are treated like the Seller's title warranty there.
`, blank(t.Price, "[PRICE]"), blank(t.Assets, "(none listed)")) + agreementTail(t)
}

func channelTransitionText(t AgreementTerms) string {
	return agreementHead("TRANSITION SERVICES AGREEMENT", t) + fmt.Sprintf(`
Handover
After escrow is funded, the Seller will transfer each item below to the Buyer, give the Buyer the access and information reasonably needed to take it over, and mark it as sent in the deal room. The Buyer will check each item and confirm it there, or raise an issue, promptly. The channel itself is transferred as the Channel terms of the asset purchase agreement say.

%[1]s

Support after the handover
%[2]s

Fees and timing
(a) These services are included in the price. No further fee is payable for them unless the parties agree one in writing.
(b) The Seller will transfer every item on the checklist within %[3]s after escrow is funded, unless the parties agree a different date in writing in the deal room. That time allows for the 7 days YouTube makes a new owner wait before they can become the primary owner. If a transfer takes longer because of YouTube or another third party, or because the Buyer accepted an invitation late, the deadline is extended for as long as that takes, as long as the Seller started the transfer in time and keeps the Buyer informed.
(c) If the Seller misses the deadline, the Buyer may raise an issue in the deal room and treat the delay as a breach of this agreement. Whether the escrowed money is then returned is decided under Escrow.com's terms.

Accounts and access after completion
Once the Buyer is the primary owner, the Seller will stop using the channel and the accounts transferred to the Buyer and will remove its own access to them, except where the Buyer asks the Seller to keep access to give the support above. The parties will agree whether, when and how viewers and sponsors are told about the new owner. Before completion neither party tells viewers, sponsors, contributors or staff about the sale without the other's consent.

Confidential information
(a) Each party will keep confidential the terms of this sale and any non-public information it receives from the other, use it only to carry out the sale and its obligations, and disclose it only to its own advisers, financing sources and staff who need it and are bound by confidentiality, or as the law requires.
(b) From completion, non-public information about the channel belongs to the Buyer, and the Seller will keep it confidential as if it were the Buyer's information.
(c) These duties last for three years after completion (or after the deal is cancelled), and for trade secrets for as long as they remain secret. Any non-disclosure agreement signed for this listing also continues on its own terms. Showing the completed sale on Product Exit with the visibility the Seller chooses there is not a breach.

Personal data
(a) Before completion, the Seller shares personal data about the channel's viewers, members, contributors or staff only where the Buyer reasonably needs it to evaluate or take over the channel, and in aggregated or anonymised form where that is enough.
(b) The Seller warrants that any personal data it transfers with the channel, such as a mailing list or contributors' details, was collected and used in compliance with the data protection laws that apply to it, and may pass to a new owner of the channel (or the Seller will give, before completion, any notice the law requires).
(c) From completion, the Buyer is responsible for that personal data under data protection law, will use it only for purposes compatible with those it was collected for, and will respect the choices people made about it.
(d) Personal data is transferred only by secure means, and not in deal room messages.
(e) Within 30 days after completion, the Seller deletes the copies of that personal data that it still holds, except copies the law requires it to keep or that it needs to give the support above, which it keeps secure and confidential and deletes when they are no longer needed.
(f) Each party tells the other without undue delay of any personal data breach affecting the channel that it learns of before completion or during the support period, and they cooperate on any notification the law requires.
`, bullets(t.HandoverItems), supportAfterHandover(t, "the channel"), plural(handoverDeadlineDays, "day")) + agreementTail(t)
}
