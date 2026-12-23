-- The Terms of Service, Acceptable Use Policy and Privacy Policy with companies
-- and social media channels in them (migration 099): what may be listed, what a
-- channel's seller must disclose, that the platform's own terms apply, that a
-- staff revenue review is a limited check, and the channel details and revenue
-- exports we keep. Everything else is the text of 095 (Terms, Acceptable Use)
-- and 098 (Privacy).
--
-- Written without counsel. Same rules as 095: UNPUBLISHED drafts whose note
-- blocks publishing until an admin deletes it at /admin/legal, and a draft an
-- admin saved (created_by set) is left alone. Publish them before turning on
-- platform_settings.channel_listings_enabled.
INSERT INTO legal_documents (kind, version, body_markdown, effective_at, requires_reacceptance)
SELECT n.kind,
       (SELECT COALESCE(max(version), 0) + 1 FROM legal_documents x WHERE x.kind = n.kind),
       n.body, now() + interval '30 days', false
  FROM (VALUES
('terms', $md$# Terms of Service

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** This text is complete and was written without counsel. Delete this note when you are ready to publish.

These Terms of Service ("Terms") are an agreement between you and Lextures LLC, a limited liability company that operates Product Exit ("Product Exit", "we", "us" or "our"). They govern your use of the Product Exit website, apps, emails, partner API and related services (the "Service").

By creating an account, or by using the Service without one, you agree to these Terms. The [Acceptable Use Policy](/legal/acceptable-use) and the [Fees](/legal/fees) page form part of these Terms. The [Privacy Policy](/legal/privacy) explains how we handle personal data. If you do not agree, do not use the Service.

**Section 24 contains an agreement to resolve disputes with us by individual binding arbitration and a waiver of class actions, unless you opt out or the law where you live does not allow it.**

## 1. What Product Exit is

1.1 Product Exit is an online marketplace where software businesses, such as SaaS products, apps, browser extensions and APIs, companies that own software and, where we offer them, social media channels, such as YouTube channels, are listed, bought and sold. We provide listings, search, messaging, offers and auctions, non-disclosure agreements, a deal room, document templates, a due-diligence data room, verification tools and related features.

1.2 We are a venue. We do not own the businesses listed, and we are not the buyer or the seller in any sale. The agreements you make with another member are between you and that member. We are not a party to them, and we do not guarantee that either side will perform them.

1.3 **We never hold the purchase money.** Deal payments are handled by Escrow.com, a licensed escrow service. Product Exit is named as the broker of record on each Escrow.com transaction only so that our success fee can be collected through it: we create the transaction from the deal's terms, and Escrow.com pays us the success fee when it releases the funds to the seller.

1.4 The Service is self-serve. We are not a business broker or agent that represents, advises or negotiates for the buyer or the seller, and we are not an escrow agent, bank, money transmitter, lender, law firm, accountant, tax adviser, investment adviser or appraiser. Where we offer an optional managed sale or assisted review, the terms of that service say what it includes. Nothing on the Service is legal, tax, financial or investment advice.

## 2. Who can use the Service

2.1 You must be at least 18 years old and able to form a binding contract. When you sign up you confirm this and give your country of residence.

2.2 If you use the Service for a company or other organisation, you confirm that you are authorised to bind it, and "you" includes that organisation.

2.3 You may not use the Service if you are the subject of sanctions administered by the United States, the United Nations, the European Union or the United Kingdom, or if you are acting for such a person. People who live in a country or region subject to comprehensive United States sanctions, as we determine from time to time, cannot make offers, bid, open deals, start escrow or receive referral rewards. Escrow.com and our other providers run their own checks and may refuse a transaction.

2.4 We may refuse, limit or end access for anyone where the law requires it or where these Terms allow it.

## 3. Your account

3.1 Give accurate and complete information and keep it up to date. One person may have one account unless we agree otherwise.

3.2 Keep your password and two-factor codes secret. Tell us promptly at support@productexit.com if you think someone else has used your account. You are responsible for what happens under your account, except where it results from our failure to protect it.

3.3 You must confirm your email address before you take actions that reach other members, such as publishing a listing, making an offer or bid, sending a message, signing a non-disclosure agreement, accepting an offer or starting escrow.

3.4 We may ask you to verify your identity (through Stripe Identity), for example before you list, before you make an offer or bid above an amount we set, or because a seller requires it. You may also choose to complete a background check (through Checkr, in the United States) or a proof-of-funds check. A check shows only what it describes, on the date it was made.

3.5 We may ask you to enter a two-factor code again before a sensitive action.

## 4. Listing a business

4.1 If you list a product, you confirm that:

- you own it, or have written authority to sell it, including the code, domains, brand, content, accounts and customer relationships that the listing says are included;
- the sale will not break any contract, licence or law, including privacy law that applies to your customers' personal data;
- everything in the listing, its figures, its documents and your answers to buyers is accurate, complete and not misleading, and you will correct anything that changes;
- you have disclosed every material fact a reasonable buyer would want to know, including liabilities, disputes, platform or account restrictions, and dependence on a few customers.

4.2 Before a listing can be published it must pass our readiness checklist, which can include proving control of its domain through a DNS record. We may require listings to be reviewed before they go live. We may reject a listing, ask for changes, remove it, or return it to draft.

4.3 New listings may be shown first to buyers with a Pro membership for a period before everyone can see them. You can end that period early or opt out.

4.4 While a listing is live you can edit its description, stats and media. You cannot change its price, format, auction settings or the handover terms you signed while it is live or once it is under offer, ended or sold.

4.5 You can require buyers to sign a non-disclosure agreement, to have a verified identity, or to show proof of funds before they see hidden parts of the listing or make an offer.

4.6 We may promote a public listing on the Service, in our emails, on our own social media pages and in advertising, using only what anyone can see on the listing page. Where Studio lets you turn social media posts off for a listing, we follow your choice.

4.7 **Social media channels.** Where we offer channel listings, you may list a channel only if you own it and may transfer it to a buyer, and you must disclose every strike, restriction, monetization limit and content-rights problem you know of. The channel and its transfer are also subject to the platform's own terms, such as YouTube's. The platform is not part of Product Exit or of the sale, and it may refuse a transfer or restrict, demonetize or remove a channel; we do not control or guarantee what it decides. Advertising accounts, such as AdSense accounts, are not transferred with a channel.

## 5. Figures, verification badges and estimates

5.1 Some listings and profiles show checks, such as a verified identity, a background check result, revenue imported from Stripe, Paddle, Lemon Squeezy or Dodo Payments, traffic imported from Plausible, control of a domain, or statistics about a GitHub repository. A check covers only the specific thing it describes, as at the time it was made. It is not a guarantee about a person or a business.

5.2 Imported figures depend on the provider's data and on our calculation methods, which have known limits that we describe next to the figures. Figures not marked as verified were supplied by the seller and we have not checked them, except as paragraph 5.5 describes.

5.3 Valuations, suggested price ranges, benchmarks, matches and tips are automated estimates or general information. They are not an appraisal, a promise of any price, or advice.

5.4 You are responsible for your own investigation before you buy or sell. Get your own legal, tax, technical and financial advice.

5.5 Where a channel listing says that our staff reviewed its revenue, a person looked at revenue documents the seller gave us, on the date shown. It is a limited check of those documents. It is not verified revenue, and we do not guarantee that the documents are genuine or complete or that the revenue will continue.

## 6. Confidential information and non-disclosure agreements

6.1 A seller may hide parts of a listing until a buyer signs a non-disclosure agreement and, where the seller chooses, approves the buyer. The agreement is between the seller and the buyer, on the text shown when it is signed.

6.2 Whether or not a separate agreement applies, you may use information that is not public, and that you receive through a listing, the data room, messages or the deal room, only to evaluate or complete the purchase. Do not disclose it to anyone except your professional advisers and financing sources who need it for that purpose and are bound to keep it confidential. This duty lasts for two years after you last receive such information, and for trade secrets for as long as they remain trade secrets. It does not cover information that is or becomes public through no fault of yours, that you already lawfully had, that you receive lawfully from someone else without a duty of confidence, or that you must disclose by law (in which case, where allowed, tell the owner first).

6.3 Watermarks and view-only settings in the data room discourage copying but cannot prevent it.

## 7. Offers, counter-offers and auctions

7.1 A buyer can make an offer on a listing. The side that did not make the latest proposal can accept, decline or counter it. A buyer can withdraw an open offer. Offers expire at the time shown. A negotiation is limited to the number of rounds we set.

7.2 In an auction, bids cannot be withdrawn through the Service. A bid placed close to the end can extend the auction. If the highest bid meets the reserve when the auction closes, a deal opens automatically. If it does not, the seller may accept the highest bid or send the bidder a counter-offer.

7.3 When an offer, counter-offer or bid is accepted, a deal opens and the listing goes under offer. Other open offers are declined, except that where a letter of intent is used they stay open, are paused when the letter is signed and are declined if the deal proceeds.

7.4 By making an offer or bid you commit to proceed in good faith on its terms if it is accepted. An accepted offer or winning bid is a commitment to negotiate and sign the deal agreements on those terms; the sale itself is made only by the signed agreements. If you fail to proceed without a good reason, we may treat it as a breach of these Terms and act under section 19.

## 8. Letters of intent, deal agreements and electronic signatures

8.1 For larger deals, or where the seller chooses, a deal starts with a letter of intent. It is non-binding except for the clauses it says are binding, such as exclusivity and confidentiality. During the letter-of-intent and due-diligence stages either party may walk away as the deal room allows. If that happens, a fixed-price listing returns to the marketplace and an auction listing ends.

8.2 We generate template agreements, such as an asset or share purchase agreement, an intellectual-property assignment and a transition or non-compete agreement, from the terms of the deal. **They are templates. They are not tailored legal advice and no lawyer has reviewed them for your sale.** Read every term and have your own lawyer review them before you sign. Parts that one party must complete, such as legal names and addresses, are filled in by the parties in the deal room. You cannot sign a document that still has blanks.

8.3 You sign on Product Exit by typing your name and confirming your consent to sign electronically. You agree that your electronic signature and electronic records have the same legal effect as a handwritten signature and paper records to the extent the law allows. We record the exact text you signed, its fingerprint, the time, and your IP address and browser details, and after a document is signed by everyone we send each party a signed PDF copy.

8.4 A seller note, earnout, share sale or support commitment is an arrangement between the buyer and the seller. We may record its schedule, send reminders and calculate measurements from connected data. We do not lend money, guarantee payment, or collect payments under these arrangements.

8.5 Escrow cannot start until both parties have signed every required agreement.

## 9. Escrow, handover and completion

9.1 Deal payments go through Escrow.com under Escrow.com's own terms, which you must accept, and you may need to complete its own verification. Payment, the inspection period, acceptance, release and refund all happen on Escrow.com. We show the status Escrow.com reports to us. We cannot move the money.

9.2 To create the Escrow.com transaction we send Escrow.com the buyer's and seller's email addresses and the deal's reference, description, items and amounts. We never show either party's email address to the other on Product Exit.

9.3 Once the money is secured with Escrow.com, the seller transfers the assets under the agreements and the handover checklist, and the buyer checks them. The buyer accepts on Escrow.com, and Escrow.com then releases the funds. A deal on Product Exit is complete when Escrow.com reports the release to the seller; the product's record in Studio then moves to the buyer. Marking a step done on Product Exit does not by itself transfer any asset or account.

9.4 Escrow.com charges its own fee, which is paid by {{escrow_fee_payer}}.

## 10. Disputes between members

10.1 Either party can raise an issue in the deal room. That pauses the deal on Product Exit, and our staff may then read the whole deal room. We may add notes, let the deal resume, cancel a deal that has not been funded, or refer a funded deal to Escrow.com's dispute process.

10.2 Money held by Escrow.com is released or returned only through Escrow.com. We are not a court or an arbitrator between members, and our decision about a deal's status on Product Exit does not decide your legal rights against each other.

## 11. Fees and payments

11.1 **Success fee.** When a deal completes, the seller pays a success fee of {{success_fee_percent}} of the agreed sale price, unless a paid listing plan or a managed sale sets a different rate as described on the Fees page, or we have agreed a lower rate with you or offered one for the listing. The rate is fixed on each deal when the deal opens. The fee is added to the Escrow.com transaction as a broker fee and taken from the sale proceeds when they are released. No success fee is due on a deal that is cancelled or refunded.

11.2 **Paid plans, placements, memberships and add-ons.** Prices and what each includes are on the Fees page. They are paid through Stripe, in the currency shown, and switched on when Stripe confirms payment. One listing-plan purchase covers one listing. Featured placements run for the days bought, even if the listing goes under offer or is withdrawn.

11.3 **Listing boosts.** A boost is advertising for one public listing that we run from our own advertising accounts for a set number of days. You and we must both approve the advertisement before it runs, and the advertising platform may refuse or stop it. The minimum reach stated when you buy is the only result we promise; a boost does not promise visits, offers or a sale. When a boost pauses, ends early or is refunded is described on the Fees page.

11.4 **Refunds.** A listing plan is not refunded once the listing is published, unless we remove the listing because of a fault on our side. Otherwise there are no automatic refunds; contact support@productexit.com about a payment. If a payment is refunded in full, what it bought ends. Boosts are refunded as the Fees page describes. Nothing in these Terms limits a right to a refund or to withdraw from a purchase that the law gives you and that cannot be excluded.

11.5 **Subscriptions.** A Pro membership renews automatically at the end of each billing period until you cancel it from your billing page. If a renewal payment fails, Pro continues for a short grace period while the payment is retried, as described on the Fees page. Deleting your account does not cancel a subscription.

11.6 **Taxes.** Prices may be shown without tax. You are responsible for taxes on your purchases and on the proceeds of any sale, except taxes on our own income.

11.7 We may change our prices and fees for the future by updating the Fees page. A change never alters the rate already fixed on an open deal or the price of a purchase already made.

## 12. Pro membership and team seats

12.1 Pro is an optional buyer subscription with the benefits listed on the Fees page, such as early access to new listings, unlimited saved searches and watchlist, and instant alerts.

12.2 A Pro member can create one team and invite others by email to use the member's seats. The owner pays for the seats and decides who has one. A team member sees the owner's name and whether their own seat is active, and never the owner's billing. The owner sees members' names and seat status, and the email addresses of invitations that are still open. Offers, agreements, watchlists and saved searches stay personal to each member. Seats end when the owner's membership ends, when an add-on lapses, or when the owner removes the member.

## 13. Dealing through Product Exit

13.1 If you are introduced to a buyer or seller, or a business, through Product Exit, you must not complete a sale of that business with that person outside Product Exit, or ask the other party to pay outside the Escrow.com transaction opened for the deal, in order to avoid our fees or escrow. This applies while the listing is live and for 12 months after your last contact about it through Product Exit.

13.2 If you break this section, the seller and the buyer who completed the sale are jointly responsible for paying us the success fee that would have been due had the sale been completed through Product Exit, and we may suspend the accounts involved.

## 14. Reviews

After a completed deal each party may review the other within the period we set. Reviews are published when both sides have submitted or after a waiting period, and cannot be edited. The person reviewed may reply once and may report a review. We may hide a review that breaks our rules. Reviews are members' opinions, not ours.

## 15. Referrals

Referral rewards, when offered, are described on the Fees page. We may hold a referral for review, for example where the accounts appear to be connected, and we may refuse or cancel a referral or reward where the deal is refunded, the rules are broken or the reward was obtained unfairly. We may change or end the referral program for the future at any time; rewards already earned are paid under the rules in force when they were earned. You are responsible for any tax on a reward and must give us the tax forms we ask for.

## 16. Third-party services

16.1 Parts of the Service depend on other companies, including Stripe, Escrow.com, Checkr, GitHub, Paddle, Lemon Squeezy, Dodo Payments, Plausible, Cloudflare, Meta and X. Their own terms apply when you use them, and we are not responsible for their services.

16.2 If you connect an account, such as Stripe, Paddle, Lemon Squeezy, Dodo Payments, Plausible or GitHub, you authorise us to read the data described when you connect it, and to keep reading it until you disconnect it or the access is revoked. After a sale, a connection the seller made before the sale stays in place, read-only, while an earnout measurement on that sale is still due, and is then disconnected. Disconnecting removes our stored access; where you gave us an API key, also delete the key at the provider.

## 17. Your content

17.1 You keep ownership of what you upload or write ("your content"). You grant us a worldwide, non-exclusive, royalty-free licence to host, store, copy, adapt for display, translate and show your content, and to let our service providers do so for us, as needed to operate, improve and promote the Service. This includes showing listings in search results, link previews, sitemaps, our email digest, our social media posts and advertising, public records of sales and our partner API, always subject to your non-disclosure and visibility settings.

17.2 The licence ends when your content is removed from the Service, except for content that other members rely on or that we must keep, such as listings that received offers, messages, deal records, signed documents and reviews, and copies in backups until they expire.

17.3 By default a completed sale appears publicly without the business's name. The seller can choose to show the name and price or to hide the sale. A success story is published only with the consent of both parties, and either can withdraw it.

17.4 You are responsible for your content and confirm that you have the rights needed to share it.

## 18. Our Service and the partner API

18.1 The Service, its software, design, text and brand belong to us or our licensors. Subject to these Terms, we grant you a personal, non-exclusive, non-transferable licence to use the Service for its intended purpose.

18.2 The partner API may be used only with a key we issued to you, within its rate limits, and for the purpose we approved. Keep your key secret. You may show listing data from the API only as the API returns it, with a link back to the listing, and must stop showing a listing that the API no longer returns. We may revoke a key at any time.

18.3 If you send us feedback, we may use it without obligation to you.

## 19. Moderation, suspension and termination

19.1 We may remove content or listings, hide reviews, limit features, decline or cancel early-stage deals, or suspend an account where we reasonably believe these Terms, the Acceptable Use Policy or the law have been broken, where there is a risk of harm or fraud to others or to us, or where the law requires it.

19.2 When we suspend an account we email the reason. A suspension removes the person's live listings, withdraws their pending offers, cancels their bids on live auctions and flags their open deals for our review. It does not reverse a deal that has already been funded; those are handled with Escrow.com. If we reinstate an account, removed listings return as drafts.

19.3 To ask us to review a decision, reply to our email or write to support@productexit.com within 30 days, explaining why. A person who was not involved in the original decision will review it and tell you the outcome.

19.4 You can delete your account from the data page in your account settings. First withdraw live listings and pending offers, finish or cancel open deals, and let any auction you lead close. Cancel subscriptions and disconnect connected accounts yourself, because deletion does not do that. Deletion takes effect 14 days after you ask, and signing in during that time cancels it. Some records are kept after deletion, as the Privacy Policy explains.

19.5 Sections that by their nature should continue after your account ends continue, including those on payments, confidentiality, signed agreements, your content licence for retained records, disclaimers, liability, indemnity and disputes.

## 20. Changes to the Service and to these Terms

20.1 We may change, suspend or stop any part of the Service. If we stop a paid feature you have already paid for and not yet used, we will refund the unused part.

20.2 When we change these Terms we publish a new version with the date it takes effect, and earlier versions remain available on this page. For a material change we publish it at least 14 days before it takes effect, tell members by email and in the app, and ask you to accept it before your next marketplace action. If you do not accept it, you can stop using the Service and delete your account.

20.3 A change never alters the fee already fixed on an open deal, or an agreement you have already signed with another member.

## 21. Disclaimers

21.1 The Service is provided "as is" and "as available". To the fullest extent the law allows, we disclaim all warranties and conditions, express or implied, including those of merchantability, fitness for a particular purpose, title and non-infringement.

21.2 We do not guarantee that a listing will sell or at what price; that any listing, figure, document, member or check is accurate, complete or reliable; that another member will perform their obligations; or that the Service will be uninterrupted, secure or free of errors.

21.3 Some jurisdictions do not allow these exclusions. Where you are a consumer, you keep the rights the law gives you that cannot be excluded.

## 22. Limitation of liability

22.1 To the fullest extent the law allows, neither we nor our officers, employees or agents are liable for any indirect, incidental, special, consequential or punitive loss, or for any loss of profits, revenue, business, goodwill, data or the value of a business, arising out of or relating to the Service or these Terms, even if we were told it was possible.

22.2 To the fullest extent the law allows, our total liability arising out of or relating to the Service or these Terms is limited to the greater of (a) the fees you paid to Product Exit in the 12 months before the event giving rise to the claim, including success fees, and (b) US$100.

22.3 We are not liable for the acts or omissions of other members, Escrow.com or other third parties, or for the businesses bought and sold through the Service.

22.4 Nothing in these Terms limits liability for fraud, for death or personal injury caused by negligence, for gross negligence or wilful misconduct, or for anything else that cannot be limited by law.

## 23. Indemnity

To the extent the law allows, you will defend, indemnify and hold harmless Product Exit and its officers, employees and agents from claims, losses, liabilities, damages and costs, including reasonable legal fees, brought by a third party and arising from: your content or listings, including inaccurate or misleading information in them; your breach of these Terms, the Acceptable Use Policy or the law; your infringement of another's rights; or a dispute between you and another member. We will tell you promptly about a claim, let you control its defence with counsel reasonably acceptable to us, and cooperate at your expense. This section does not apply to consumers where the law does not allow it.

## 24. Disputes with us

24.1 **Governing law.** These Terms, and any dispute between you and us arising out of or relating to them or the Service, are governed by the laws of the state of the United States in which Lextures LLC is organised, without regard to its conflict-of-law rules, and the United States Federal Arbitration Act governs the agreement to arbitrate in this section. If you are a consumer living in the European Union or the United Kingdom, you also have the protection of the mandatory laws of the country where you live, and you may bring proceedings in its courts.

24.2 **Talk to us first.** Before starting proceedings, send a written description of the dispute and what you want to support@productexit.com. We will try to resolve it with you informally within 60 days.

24.3 **Arbitration.** If it is not resolved, any dispute between you and us arising out of or relating to these Terms or the Service will be resolved by final and binding arbitration on an individual basis, administered by the American Arbitration Association under its Consumer Arbitration Rules (if you use the Service as an individual for personal purposes) or its Commercial Arbitration Rules (otherwise). The arbitration will be held by video or on written submissions. If the arbitrator decides that a hearing in person is needed, it will be held in the county where you live (or, for an organisation, where it has its principal place of business) if that is in the United States, and otherwise at a place the arbitrator chooses that is reasonably convenient for both of us. Judgment on the award may be entered in any court with jurisdiction.

24.4 **Exceptions.** Either party may bring an individual claim in a small-claims court, and either party may seek urgent injunctive relief in court to protect intellectual property or confidential information. Claims that cannot be arbitrated by law are brought in the state and federal courts of the state whose law governs these Terms, and both parties consent to their jurisdiction.

24.5 **No class actions.** You and we may bring claims against each other only individually, not as a plaintiff or class member in a class, collective or representative proceeding, and the arbitrator may not consolidate claims. If this paragraph is found unenforceable for a claim, that claim must be heard in court and not in arbitration.

24.6 **Opting out.** You can opt out of arbitration by emailing support@productexit.com, from the address on your account, within 30 days after you first accept these Terms, saying that you opt out of arbitration.

24.7 This section does not apply to consumers living in the European Union or the United Kingdom, or anywhere else the law does not allow pre-dispute arbitration agreements with consumers.

## 25. General

25.1 **Entire agreement.** These Terms, with the documents they refer to, are the whole agreement between you and us about the Service and replace any earlier understanding. Agreements you sign with another member are separate.

25.2 **Severability.** If any part of these Terms is found unenforceable, the rest remains in effect and that part is enforced as far as the law allows.

25.3 **No waiver.** If we do not enforce a right, we have not given it up.

25.4 **Assignment.** You may not transfer your rights or obligations under these Terms without our written consent. We may transfer ours as part of a merger, acquisition or sale of assets, or to an affiliate, and will tell you if we do.

25.5 **Events outside our control.** We are not responsible for delay or failure caused by events beyond our reasonable control, including failures of our providers, networks or utilities.

25.6 **Notices.** We send notices to the email address on your account or show them in the Service. You send notices to support@productexit.com.

25.7 **Language.** These Terms are written in English. A translation is for convenience only, and the English version prevails.

25.8 **No third-party beneficiaries.** Only you and we can enforce these Terms.

## 26. Contact

Product Exit is operated by Lextures LLC. Contact us at support@productexit.com. We will give you our postal address if you ask for it.
$md$),

('acceptable_use', $md$# Acceptable Use Policy

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** This text is complete and was written without counsel. Delete this note when you are ready to publish.

This policy applies to everyone who uses Product Exit, which is provided by Lextures LLC. It is part of the [Terms of Service](/legal/terms). It describes what you must not do and what we do when the rules are broken. If something is not listed here but is unlawful, deceptive or harmful to others, it is not allowed either.

## 1. Listings

Do not:

1.1 list a product, domain, brand, codebase, account or audience that you do not own or are not authorised to sell;

1.2 misstate or hide revenue, costs, profit, churn, customers, users, traffic, ownership, liabilities, legal claims, platform restrictions or the reason you are selling;

1.3 manipulate figures that are imported or verified, for example with artificial or self-funded transactions, refunds timed around a sale, bought traffic presented as organic, or by connecting a payment, analytics or code account that does not belong to the product;

1.4 list a business that is unlawful where it operates or is sold, or one whose main activity is: selling illegal drugs, weapons or counterfeit goods; gambling or lotteries without the required licences; unlicensed financial, lending, money transmission or investment services; pyramid or multi-level marketing schemes; sexual content involving minors, or non-consensual sexual content; malware, spyware, stalkerware, credential theft or tools whose main use is to break into systems or evade security; spam, fake reviews, fake followers or engagement farming; or evading sanctions or export controls;

1.5 offer personal data for sale as a product, or transfer customers' personal data in a way that privacy law or your own privacy policy does not allow;

1.6 upload content that infringes copyright, trade marks, trade secrets, privacy or other rights;

1.7 use a listing to advertise something other than the sale of the business, or create duplicate listings of the same business;

1.8 list a social media channel that has bought, exchanged or artificial subscribers, followers, views, likes, comments or watch time;

1.9 list a social media channel without disclosing its strikes, restrictions, monetization limits and any enforcement by the platform that you know of, or list one that the platform's terms do not let you transfer;

1.10 list a social media channel whose videos, music, images, voices or other content you do not have the rights to use and pass on, or hide that its content is reused from others or made with artificial intelligence.

## 2. Identity, accounts and verification

Do not:

2.1 impersonate a person or organisation, or give false identity, residence or age details;

2.2 upload forged or altered bank statements, proof of funds, identity documents, tax forms or other documents;

2.3 share, sell or lend your account, or open new accounts to get round a suspension, a removal or a limit;

2.4 use the Service if you are subject to sanctions, or on behalf of someone who is.

## 3. Offers, auctions and deals

Do not:

3.1 make offers or bids that you do not intend to honour or cannot pay for;

3.2 bid on, make offers on, or watch your own listing through another account, or arrange with others to raise or hold down a price (shill bidding or bid rigging);

3.3 create offers, reviews, referrals or accounts to mislead others or to collect rewards you have not earned, including referring yourself;

3.4 arrange a sale outside Product Exit, or ask the other party to pay outside the Escrow.com transaction opened for the deal, to avoid our fees or escrow after being introduced through Product Exit;

3.5 ask for or give payment details, deposits or "reservation fees" in messages; all deal payments go through Escrow.com;

3.6 walk away from a deal in bad faith, or use the letter-of-intent or due-diligence stage only to gather confidential information.

## 4. Confidential information

Do not:

4.1 disclose or misuse information received under a non-disclosure agreement, in a data room, in messages or in a deal room;

4.2 remove or obscure watermarks, or get round view-only, early-access or visibility settings;

4.3 contact a seller's customers, staff, suppliers or partners about the business without the seller's permission;

4.4 use what you learn to copy the business or to compete with it unfairly.

## 5. Messages and reviews

Do not:

5.1 harass, threaten, intimidate, discriminate against or abuse anyone;

5.2 send spam, advertising, unsolicited bulk messages or chain messages;

5.3 send malicious files or links, or try to obtain passwords, codes or payment details (phishing);

5.4 post reviews that are false, bought, swapped for favours, retaliatory or about something other than the deal;

5.5 publish another person's private information, including their email address or contact details, without their permission.

## 6. The Service and its data

Do not:

6.1 access an account, listing, file, data room or system you are not authorised to access;

6.2 probe, scan or test the security of the Service without our written permission. If you find a vulnerability, report it privately to support@productexit.com, give us a reasonable time to fix it before disclosing it, and do not access or change other people's data. We will not pursue good-faith research that follows these rules;

6.3 get round rate limits, bot checks, access controls, early access, paid features or usage limits;

6.4 scrape, crawl, harvest or bulk-copy listings, profiles or other data, except through the partner API with a key we issued to you. Do not share or sell your key. Search engines may index public pages as allowed by our robots.txt;

6.5 interfere with or disrupt the Service, overload it, upload malware, or use it for any unlawful purpose;

6.6 use data from the Service to build a competing database or marketplace, or to send unsolicited marketing.

## 7. Reporting a problem

You can report a listing, a message or a review about you from the page it appears on, raise an issue in a deal room, or email support@productexit.com. To report that your intellectual property is infringed, email support@productexit.com with: your contact details; a description of the work or mark; where the infringing material is on Product Exit; a statement that you believe in good faith that the use is not authorised; and a statement, under penalty of perjury, that your notice is accurate and that you own the right or are authorised to act for the owner, with your physical or electronic signature. We may remove the material and forward the notice to the member concerned. If you are that member and believe the material was removed by mistake or misidentified, you can reply with: your contact details; what was removed and where it was; a statement, under penalty of perjury, that you believe in good faith that it was removed by mistake or misidentification; your consent to the jurisdiction of the courts where you live (or, outside the United States, of the courts of the state where Lextures LLC is organised) and to accept service from the person who complained; and your physical or electronic signature. We may restore the material unless the person who complained tells us they have started legal action. We suspend members who infringe repeatedly.

## 8. What we do

8.1 We check listings with automated signals, such as risk flags at publishing and flags for bids or offers from accounts that appear connected to the seller, and our staff review flags, reports and, where we require it, listings before they go live. Automated signals do not by themselves block anyone; a person decides.

8.2 If we believe this policy has been broken, we may, depending on how serious it is: ask for changes; remove a listing, message or attachment; hide a review; void bids; decline offers; hold or cancel a referral reward; cancel a deal that has not been funded; refer a funded deal to Escrow.com; limit features; or suspend an account. A suspension removes the person's live listings, withdraws their offers and cancels their bids on live auctions, and we email them the reason.

8.3 We may report unlawful conduct to the authorities and cooperate with them, and we may share information with Escrow.com and our payment providers to prevent fraud.

8.4 To ask us to review a decision, write to support@productexit.com within 30 days, as described in the Terms of Service. A person who was not involved in the original decision will review it.
$md$),

('privacy', $md$# Privacy Policy

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** This text is complete and was written without counsel. Delete this note when you are ready to publish.

This policy explains how Lextures LLC, which operates Product Exit ("Product Exit", "we", "us"), collects, uses, shares and protects personal data when you use the Product Exit website, apps, emails and partner API (the "Service"), and the choices and rights you have.

We are the controller of the personal data described here (for California law, the "business"). Contact us about privacy at support@productexit.com, with "Privacy" in the subject. We have not appointed a data protection officer, because the law does not currently require us to.

## 1. What we collect

**1.1 Account and profile.** Email address, display name, password (stored only as a one-way Argon2id hash), first and last name, headline, description, skills, photo, time zone, display currency, country of residence, your confirmation that you are 18 or older, email preferences, and your acceptance of legal documents with the time, IP address and browser details.

**1.2 Security.** Sign-in session records, two-factor settings and recovery codes (stored encrypted or hashed), and failed sign-in attempts with the email address, IP address and browser details. When you choose a password, your browser sends it to us and our server checks it against Have I Been Pwned (see section 4).

**1.3 Buyer information.** Buyer type, company name, description, budget, interests, revenue range, past acquisitions, website and LinkedIn links, saved searches, watchlist, invitation choices and team membership. If you ask for a proof-of-funds badge, the statement you upload and the resulting funds range.

**1.4 Seller information.** Products and listings, descriptions, logos, images, video links, revenue, cost and traction figures, handover details, domain checks and files in your data room. If you sell a social media channel: its link, topic, subscriber and view figures, monetization, strikes, content notes, revenue and profit, and, if you ask our staff to review its revenue, the revenue exports and screenshots you upload, the period they cover and the result.

**1.5 Identity and background checks.**
- Identity: Stripe collects your identity document and a selfie on its own page. We keep a session identifier, the status, any error code and when you were verified. We do not read or store your document images, date of birth or identity number.
- Background check (United States only, optional): we send Checkr your first and last name, email address, our account identifier and work location. Checkr collects other details, including any Social Security number, on its own page. We never receive a Social Security number. We keep Checkr's identifiers, the invitation link and the status and result of the check.

**1.6 Connected accounts.**
- Revenue (Stripe, Paddle, Lemon Squeezy, Dodo Payments): we store an encrypted access token or API key and an account reference, and read subscription and billing records to calculate monthly figures such as revenue, customer counts and concentration. Those records can contain your customers' identifiers while we process them; we store the calculated figures, not a list of your customers.
- Traffic (Plausible): we store your encrypted Plausible Stats API key and the site identifier, and import monthly visitor and pageview totals for the site.
- GitHub: we store installation and repository details and statistics, and your GitHub account name if you prove it during a handover. GitHub's user sign-in tokens are used once and never stored. We do not store your source code.

**1.7 Marketplace activity.** Offers, bids, messages and attachments, non-disclosure agreements, data-room views, downloads and questions, deal records, handover notes, issues raised, reviews and reports, and the members you block. We don't tell a member that you blocked them.

**1.8 Signatures.** When you sign anything on Product Exit (deal agreements, letters of intent, amendments, non-disclosure agreements, seller notes, earnouts and handover terms) we record the name you typed, your consent to sign electronically, the exact text you signed and its fingerprint, the time, and your IP address and browser details. When a document is signed by everyone we create a signed PDF for each party. Your copy shows your own IP address and browser, never the other party's.

**1.9 Payments.** Purchases, amounts, dates and Stripe identifiers. Card details are entered on Stripe's pages and we never receive them. For deals, the transaction status from Escrow.com.

**1.10 Referrals.** Your referral code, who referred you, a keyed hash (HMAC) of the IP address you signed up from (used only to detect self-referral; we cannot reverse it to the address), your company email domain, rewards and payment references. Before paying rewards above a yearly threshold we need a W-9 form, which contains your legal name, address and taxpayer identification number (such as a Social Security or employer identification number); only administrators can open it.

**1.11 Visitors without an account.** The email address and figures you enter to receive a valuation report, and your marketing choice. The email address you give for the weekly digest.

**1.12 Technical data.**
- Listing views: we count them with a visitor hash made from your IP address and browser details mixed with a secret that changes every day, so the same visitor cannot be linked from one day to the next. We never store the raw IP address for this. We record the kind of source a visit came from (such as search, social, an email alert, an advertisement or an AI assistant), not the full referring address.
- Abuse prevention: IP addresses and email addresses are used briefly in rate-limit counters. Signup, sign-in, the valuation tool and the newsletter form use Cloudflare Turnstile to tell people from bots.
- Email delivery: if an email to you bounces permanently or you mark it as spam, our email provider tells us and we record that the address should not be emailed, with the reason. We keep only a hash of the address in the event record.
- iPhone and iPad app: if you allow notifications, we store the device token Apple gives the app, linked to your account, so we can send them to that device. The app keeps your sign-in in the device's Keychain and a few settings on the device. It uses the camera or a photo only when you choose to add one. It contains no advertising identifiers, trackers or third-party analytics.
- Logs: our servers record requests (such as the route, status and timing) and errors.
- If your browser reports a content-security problem, we may log a sample of the report without its query string.

## 2. What other people can see

- **Your public profile**, visible to anyone: display name, photo, headline, description, skills, verification badges, when you joined, a summary of your deal history and ratings, and reviews with your replies.
- **A buyer profile**, if you save one: its type, company name, description, budget, interests, revenue range, past acquisitions, links and any verified funds range also appear on your public profile.
- **Published listings** are public, except parts the seller hides behind a non-disclosure agreement. They can appear in search engines, link previews, our weekly digest, our partner API, posts on our own social media pages and advertisements. Posts and advertisements use only what anyone can see on the listing page.
- **Completed sales** can appear publicly. By default the business name is left out, and category, business type and price and revenue ranges are shown. The seller can show the name and price, or hide the sale.
- **Other members** see what you send them or do with them. A seller sees who made an offer or bid, sent a message, signed a non-disclosure agreement or opened data-room files, and a summary of the buyer. Sellers only see counts of buyers matched or invited to a listing until a buyer engages. Documents buyers open may be watermarked with their display name and the date. **We never show your email address to the other party.**
- **Teams.** If you join a Pro buyer team, you see the owner's name, and the owner sees your display name, when you joined and whether your seat is active. The owner also sees the email addresses they typed for invitations that are still open. Neither sees the other's offers, agreements, watchlists or saved searches, and members never see the owner's billing.
- **Our staff** see account details and what is needed to run and protect the Service, including uploaded proof of funds, W-9 forms and channel revenue exports (administrators only; buyers never see the exports), reported content, a whole deal room when an issue is raised, buyer inquiries on a listing in a managed sale (the assigned broker and administrators), and a data room when you agree to an assisted review. Staff access to a deal room is recorded.

## 3. Why we use it, and our legal bases

| Purpose | Legal basis (GDPR and UK GDPR) |
|---|---|
| Create and run your account, listings, search, messages, offers, auctions, deals, signatures, data rooms and handovers | Performance of our contract with you |
| Take payments, run subscriptions and pay referral rewards | Contract; legal obligation for tax records |
| Identity, background and funds checks you start or a seller requires, and channel revenue reviews you ask for | Contract; our legitimate interest in a trustworthy marketplace |
| Keep the Service secure and prevent fraud, abuse, shill bidding and self-referral (rate limits, sign-in lockouts, risk flags, password breach checks, bot checks) | Legitimate interests in protecting members and the Service; legal obligation where it applies |
| Sanctions screening on offers, bids, deals and escrow | Legal obligation; legitimate interests |
| Service emails and in-app notifications about your account, listings, offers and deals | Contract |
| Push notifications to the iPhone and iPad app | Contract, and only if you allow them on your device. You can turn them off in the device's settings at any time |
| Weekly digest, search alerts and listing invitations | Consent where the law requires it (for example a visitor's newsletter signup); otherwise legitimate interests in telling members about relevant listings, which you can turn off at any time |
| Seller analytics, valuations, matching and benchmarks | Legitimate interests in helping buyers and sellers |
| Keep evidence of agreements and acceptances, and handle disputes | Legitimate interests in establishing and defending legal claims; legal obligation |
| Understand and improve the Service (listing-view counts and error logs) | Legitimate interests |
| Promote public listings on our social media pages and in advertising | Contract, for advertising a seller buys; otherwise legitimate interests in finding buyers for listings |
| Comply with law, requests from authorities and our tax and accounting duties | Legal obligation |

Where we rely on legitimate interests, we have weighed them against your rights, and you can object (section 8). Where we rely on consent, you can withdraw it at any time without affecting what happened before.

**Automated steps.** Some steps are automated: risk flags on listings and possible shill bids for staff review, referral fraud signals that hold a reward for review, temporary sign-in lockouts after repeated failed attempts, matching, valuation estimates, and the refusal of offers, bids, deals and escrow for residents of a comprehensively sanctioned country or region. None of them is a decision with legal or similarly significant effects made without a person able to review it: flags and held referrals are decided by our staff, lockouts end on their own, and you can ask a person to review the sanctions refusal by contacting us.

**Marketing email.** You can turn off optional emails in your settings, or with the unsubscribe link in every optional email. The weekly digest is on by default for members who have a buyer profile, saved search, watched listing, offer or bid, until they choose otherwise. Visitors confirm their address before receiving it.

## 4. Who we share it with

We do not sell your personal data, and we do not share it for cross-context behavioural advertising. We share it only as follows.

**4.1 Service providers.** These process data for us under data processing terms that limit their use of it to providing their service:

| Provider | What it does | Data involved |
|---|---|---|
| DigitalOcean | Hosting of the site, API and database, and file storage | All data the Service handles, including account, marketplace and deal data, IP addresses and browser details, uploaded files, signed PDFs and account exports |
| Cloudflare | Turnstile bot checks on the signup, sign-in, valuation and newsletter forms | IP address, and browser and device details |
| Resend | Sending email, and reporting bounces and spam complaints | Your email address, name and the content of emails to you |
| Stripe (Billing and Checkout) | Payments, subscriptions, invoices and tax | Name, email address, account identifier, purchases and the payment details you give Stripe |

**4.2 Independent providers you deal with through us.** These use your data under their own privacy policies:

| Provider | What it does | Data involved |
|---|---|---|
| Stripe Identity | Identity verification | Our account identifier; the document and selfie you give Stripe |
| Escrow.com | Escrow for deals | Buyer and seller email addresses, deal reference, description, items and amounts, and what you give Escrow.com |
| Checkr | Background checks you start | The details in section 1.5 |
| Stripe (Connect), Paddle, Lemon Squeezy, Dodo Payments | Revenue data from the seller's own account, if connected | The authorisation or API key and the billing records read with it |
| Plausible (seller's own account) | Traffic figures from the seller's own site, if connected | The seller's Stats API key and site totals read with it |
| GitHub | Repository statistics and transfer checks, if connected | Authorisation, repository and account information |

**4.3 Other services we contact.**
- **Have I Been Pwned.** When you set a password we send only the first 5 characters of the password's SHA-1 hash, never the password or the full hash, and check the list of matches we get back on our own server. No account details are sent.
- **Apple.** If you allow notifications in the iPhone or iPad app, we send them through Apple's Push Notification service. Apple receives the device token, a general title such as "New message", the number of unread notifications, and the reference and page to open. We never put names, amounts or the text of messages in them. Apple handles this data, and your download of the app from the App Store, under its own privacy policy.
- **European Central Bank.** We fetch public exchange rates. No personal data is sent.
- **Websites and DNS.** When a seller asks us to fill in a listing from a website, or to check a domain, our server fetches that website or looks up its DNS records.
- **Facebook, Instagram and X.** We post public listings on our own pages and, when a seller buys a boost, advertise the listing on Facebook and Instagram. We send Meta and X only what anyone can see on the listing page, such as the name (or only the category, if the seller hides the name), tagline, price, images and verified figures. We do not send them data about our members or visitors to choose who sees an advertisement, we do not put their tracking pixels on our site, and the results they give us are totals that identify no one.
- **Video players.** A listing with a YouTube, Vimeo or Loom video loads the player from that company, which receives your IP address and may use its own cookies or storage under its own policy. YouTube videos are loaded from its privacy-enhanced domain.

**4.4 Other disclosures.** We may disclose data to our professional advisers; to authorities or others where the law requires it or to respond to valid legal process; to protect the rights, property or safety of our members, the public or us; and to a buyer or successor, under confidentiality, in a merger, financing, acquisition or sale of all or part of our business.

## 5. International transfers

Our providers process data in the United States and in other countries where they or their sub-processors operate. When personal data from the European Economic Area, the United Kingdom or Switzerland goes to a country without an adequacy decision, we rely on the European Commission's Standard Contractual Clauses (with the UK Addendum and Swiss amendments), or on the provider's certification under the EU-US Data Privacy Framework and its UK and Swiss extensions. You can ask us for a copy of the relevant safeguards.

## 6. How long we keep it

We keep personal data only as long as we need it for the purposes above. Where the table gives no fixed period, it says how we decide:

| Data | How long |
|---|---|
| Account details and profile | Until your account deletion takes effect (see below) |
| Saved searches, watchlist, buyer profile, invitations, team membership and notifications | Until you delete them, or your account is deleted. In-app notifications are deleted after 90 days in any case |
| Notification device token | Until you sign out in the app, reset your password or your account is deleted, or it is replaced by newer devices on your account. If Apple tells us a token no longer works, we stop using it |
| Members you block | Until you unblock them, or either account is deleted |
| Proof-of-funds statement | Deleted 30 days after it is reviewed (kept until then, or until replaced). The verified range is valid for 90 days and the result is kept until account deletion |
| Social media channel details and the result of a revenue review | With the product's listing records (below) |
| Channel revenue exports and screenshots | With the product. Deleted when the product is deleted or your account deletion takes effect, whichever is first |
| Raw listing-view records with the daily visitor hash | About 30 days, and only after they have been added to daily totals. Daily totals contain no visitor hashes and are kept |
| Rate-limit counters | Until the limit window ends, then removed |
| Account data export files | 7 days after they are ready |
| Unconfirmed digest signup | Deleted after about 30 days |
| Digest address after you unsubscribe, and email suppression records | As long as needed to make sure we do not email that address again |
| Valuation report requests | While we need them to answer you and to understand how the tool is used, or until you ask us to delete them. If you create an account with the same email address, they are linked to it |
| Sign-in session records | As long as needed to keep your account secure and investigate misuse |
| Failed sign-in records | As long as needed to detect and investigate attacks on accounts |
| Offers, bids, deals, agreements, signature records, signed PDFs, messages, attachments, reviews and listings that received offers | As long as other parties rely on them and they may be needed to establish or defend legal claims, normally at least 7 years after the deal or listing ends. This includes the time after an account is deleted |
| Legal acceptances and records of staff actions | While your account exists, and normally at least 7 years after, as evidence of what was agreed and done |
| Billing, referral and tax records, including W-9 forms and signup hashes | As long as tax and accounting law requires, normally at least 7 years after the end of the tax year they relate to |
| Revenue and traffic figures imported from connected accounts | With the product's listing records (above). Stored access tokens and keys are deleted when the account is disconnected or the access is revoked |
| A seller's revenue connection after a sale | Kept, read-only, while an earnout measurement on that sale is still due, then disconnected and its stored access deleted. Figures already imported are kept with the product |
| Identity and background-check status and provider identifiers, and two-factor records | While your account exists. After it is deleted we keep what is needed as part of deal and security records, normally for at least 7 years |
| Server logs | A short period: logs have a size limit, and the oldest entries are deleted as new ones are written |
| Backups | Replaced on a regular schedule, normally within about two months |

**Account deletion.** You can ask for deletion when you have no live listing, open deal, pending offer or leading bid. After 14 days (signing in during that time cancels it) we replace your email address and name with placeholders, remove your password, profile text, photo and country, delete your saved searches, watchlist, buyer profile, proof of funds, channel revenue exports, notifications, digest signup and team memberships, end all your sessions, and delete products that were only drafts or never listed. Records in the table that are kept after deletion can still identify you, for example the name you typed on a signature, a message you sent, or the IP address in a signature record. Signed PDFs are kept for both parties after either account is deleted. Deletion does not cancel a subscription or disconnect connected accounts, so do both first.

## 7. Cookies and browser storage

Product Exit sets one cookie: an essential sign-in cookie that keeps you logged in. It is sent only to our sign-in endpoints, cannot be read by scripts, and lasts up to 30 days from when it was last renewed.

The web app also uses your browser's storage for essential purposes. Local storage keeps several tabs signed in consistently and remembers that you closed the cookie notice or an onboarding panel. Session storage, which is cleared when you close the tab, holds items briefly while you complete a step, such as an email confirmation or team invitation link, a referral code until you sign up, a listing you asked to watch before signing in, a valuation you entered, or the page to return to after connecting GitHub. If you upload a profile photo, the browser's own database (IndexedDB) keeps the original image and your crop settings on that device only, so you can adjust the crop later; we receive only the cropped photo.

Pages run by others, such as Stripe Checkout, Stripe Identity, Escrow.com and embedded video players, may use their own cookies. The Cloudflare Turnstile bot check on our forms runs in a frame from Cloudflare and may keep what it needs to do the check there. See our [Cookie Policy](/legal/cookies) for details.

## 8. Your choices and rights

**8.1 In your account** you can edit your profile, change email preferences, disconnect connected accounts, download an export of your data (once every 24 hours) and request deletion. The export contains your main account records and files; for anything else, ask us.

**8.2 Everyone.** You can ask us for access to, correction or deletion of your personal data. We will answer every request, wherever you live.

**8.3 EEA, UK and Switzerland.** You have the right to access, rectify, erase, restrict and port your data, to object to processing based on legitimate interests (including direct marketing, at any time), to withdraw consent, and to complain to your local data protection authority. We respond within one month, which can be extended by two months for complex requests.

**8.4 California and other US states with privacy laws.** You have the right to know the categories and specific pieces of personal information we collect, use and disclose; to delete it; to correct it; and not to be discriminated against for using these rights. In the last 12 months we collected the categories described in section 1: identifiers, customer records, commercial information, internet activity, approximate location from IP address, professional information, and sensitive information limited to account login credentials, which we use only to provide and secure the Service. We disclosed them for business purposes to the providers in section 4. **We do not sell or share personal information, as those terms are defined in California law, and we have no actual knowledge of selling or sharing the data of anyone under 16.** Because we do not sell or share, a Global Privacy Control signal has nothing further to switch off. We respond within 45 days, which can be extended once by 45 days. You can appeal a decision by replying to our answer; if you are still unsatisfied, you can contact your state attorney general.

**8.5 How to make a request.** Email support@productexit.com from the address on your account, or sign in and contact us. We may ask for information to confirm your identity before acting. You can use an authorised agent, who must show us your signed permission, and we may still ask you to confirm your identity directly.

**8.6 Limits.** Some data cannot be deleted while we need it, for example records other parties rely on, signed agreements, and data we must keep by law (see section 6). We will tell you when this applies.

## 9. Security

We protect personal data with measures that include encrypted connections (TLS), Argon2id password hashing, a check of new passwords against known breaches, encryption of stored connection credentials (AES-GCM), short-lived access tokens with rotating refresh tokens, optional two-factor authentication (required for our administrators), rate limits and sign-in lockouts, access checks on every request for private data, watermarking of buyer documents, and audit records of sensitive actions. No service is completely secure. If a breach affects your personal data, we will notify you and the regulators as the law requires.

## 10. Children

Product Exit is only for people aged 18 or older, and we do not knowingly collect personal data from anyone under 18. If you believe a child has given us personal data, contact us and we will delete it.

## 11. Changes to this policy

When this policy changes we publish a new version with the date it takes effect, and earlier versions remain available on this page. For a material change we publish it at least 14 days before it takes effect, tell members by email and in the app, and ask you to accept it before your next marketplace action.

## 12. Contact

Product Exit is operated by Lextures LLC. Email support@productexit.com with "Privacy" in the subject. We will give you our postal address if you ask for it.
$md$)
  ) AS n (kind, body)
ON CONFLICT (kind) WHERE published_at IS NULL
DO UPDATE SET body_markdown = EXCLUDED.body_markdown,
              effective_at = EXCLUDED.effective_at,
              requires_reacceptance = false
        WHERE legal_documents.created_by IS NULL;
