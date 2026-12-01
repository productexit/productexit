-- Launch readiness L-1 and L-2.
--
-- 1. The fees page is rewritten to list everything Product Exit charges, and
--    published. Its {{...}} values are filled from platform_settings and the
--    billing catalog when it is shown (service/legal_fees.go).
-- 2. Full drafts of the Terms, Privacy Policy and Acceptable Use Policy are
--    loaded UNPUBLISHED. They hold [BRACKETED] points for counsel. An admin
--    edits and publishes them at /admin/legal; nothing here changes what is in
--    force, signup, or re-acceptance.

DO $m$
DECLARE
    fees_body CONSTANT text := $md$# Fees

This page lists what Product Exit charges. The rates, prices and limits on it are filled in from the platform's live settings and price catalog each time it is shown.

## What is free

- Creating an account, and browsing and searching the marketplace.
- The valuation calculator, and the estimate it can email to you.
- Listing a product on the Basic plan. A success fee applies if it sells.
- Making offers, counter-offers and bids.
- The free buyer plan.
- Product Exit does not charge you a separate fee to verify your identity or to start a background check.

## Success fee

- **Success fee:** {{success_fee_percent}} of the sale price, charged to the seller when a deal completes.
- It is added to the Escrow.com transaction as a broker fee that the seller pays out of the sale. If a deal is cancelled or the payment goes back to the buyer, the deal has not completed.
- The rate is fixed on each deal when the deal opens. A paid listing plan can set a different rate (see below). A listing in a managed sale can have its own rate, which replaces the plan's rate.
- The same applies to deals from accepted offers and from auctions, and to asset sales and share sales.
- The fee is calculated on the agreed sale price. We do not currently charge a success fee on amounts paid later under an earnout.
- {{seller_note_fee}}{{broker_fee_invoice}}

## Escrow.com's fee

- **Escrow.com fee:** paid by {{escrow_fee_payer}}. This is Escrow.com's own charge, separate from our success fee. Escrow.com sets the amount.

## Listing plans

You choose a plan when you publish a draft listing. Basic is free. Plus and Premium are paid once, for one listing.

{{listing_plans}}

About plan purchases:

- When your payment for a plan is confirmed, we publish the draft you paid for, or send it to review if review is required. If it cannot be published at that point, we keep the payment against that product, email you the reason, and you can publish once it is fixed.
- One purchase pays for one listing. A relisted auction is a new listing and needs a new purchase.
- **Refunds:** a plan payment is not refunded after the listing is published, unless we remove the listing because of a fault on our side.

## Featured placements

A featured placement shows a published listing in a labelled featured area. It is paid once, per listing, for a set number of days.

{{featured_placements}}

About placements:

- The featured area shows a limited number of listings at a time and rotates between those eligible, so a placement is not shown on every visit.
- A new placement starts after any you have already bought, and not before the listing is visible to everyone.
- A listing is shown there only while it is published. The paid days keep running if it goes under offer, is withdrawn or is removed.
- Featuring does not change the order of search results.
{{referral_perk}}

## Pro buyer membership

Pro is an optional subscription for buyers.

{{buyer_pro_plans}}

Pro includes:

{{early_access_benefit}}
- Unlimited saved searches (the free plan allows {{free_saved_search_limit}}) and an unlimited watchlist (the free plan allows {{free_watchlist_limit}} listings).
- Instant search alerts, as well as daily and weekly ones.
- The full history of a listing's monthly revenue figures, and CSV export of those figures, where you are allowed to see the financials.
- A "Pro buyer" badge that sellers can see.

About subscriptions:

- A subscription renews automatically at the end of each billing period until it is cancelled.
- You can manage or cancel it from your billing page, which opens Stripe's customer portal. If it is cancelled at the end of the period, Pro lasts until then. If it is ended immediately, Pro ends then.
- A change to a listed price applies to new purchases. It does not by itself change the price of a subscription that is already running.
- {{billing_grace}}
- **Deleting your account does not cancel a subscription.** Cancel it from your billing page first.

## Valuation report

A detailed estimate for one of your products, made from its recorded figures the first time you open it and not updated afterwards. It is an estimate, not an appraisal or financial advice. A listing on the Plus or Premium plan includes it while the listing is on that plan.

{{valuation_report_price}}

## Assisted due diligence

A Product Exit reviewer looks through the data room for a deal in due diligence and sends the buyer a report.

{{dd_review_price}}

About the review:

- You can buy it while you are the buyer on a deal in due diligence. The seller must agree before the reviewer can open the data room.
- One purchase covers one review request. It is used up when you make the request, and cancelling the request does not restore it automatically.

{{other_products}}## Managed sales

If your listing's asking price is {{managed_sale_min}} or more, you can ask us about a managed sale. Sending the request is free. A managed listing can have its own success fee, set by Product Exit, in place of the standard or plan rate.

## Referral program

{{referral_program}}

## Paying for plans and add-ons

- Listing plans, featured placements, Pro and add-ons are paid through Stripe Checkout, in the currency shown next to the price. They are switched on when Stripe confirms the payment.
- If a payment is refunded in full, what it bought ends. A partial refund does not end it.
- Apart from the plan rule above, there is no automatic or self-service refund. Contact support@productexit.com about a payment. Nothing on this page limits any right you have under the law.

## Tax

{{tax_treatment}}
$md$;
    next_version int;
    published_version int;
BEGIN
    SELECT COALESCE(max(version), 0) + 1 INTO next_version FROM legal_documents WHERE kind = 'fees';

    -- A fees page an admin published is theirs: ours is only offered as a draft.
    IF EXISTS (SELECT 1 FROM legal_documents
               WHERE kind = 'fees' AND published_at IS NOT NULL AND created_by IS NOT NULL) THEN
        INSERT INTO legal_documents (kind, version, body_markdown, effective_at)
        SELECT 'fees', next_version, fees_body, now() + interval '30 days'
        WHERE NOT EXISTS (SELECT 1 FROM legal_documents WHERE kind = 'fees' AND published_at IS NULL);
        RETURN;
    END IF;

    -- The new version follows the last published one. An open fees draft keeps
    -- its text but moves above it, so publishing it later still supersedes this.
    SELECT COALESCE(max(version), 0) + 1 INTO published_version
    FROM legal_documents WHERE kind = 'fees' AND published_at IS NOT NULL;
    UPDATE legal_documents SET version = next_version
    WHERE kind = 'fees' AND published_at IS NULL AND version <= published_version;

    INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, requires_reacceptance)
    VALUES ('fees', published_version, fees_body, now(), now(), false);
END
$m$;

-- Drafts, only where the kind has none. The effective date is a placeholder 30
-- days out for the admin to change before publishing.
INSERT INTO legal_documents (kind, version, body_markdown, effective_at, requires_reacceptance)
SELECT d.kind,
       (SELECT COALESCE(max(version), 0) + 1 FROM legal_documents x WHERE x.kind = d.kind),
       d.body,
       now() + interval '30 days',
       false
FROM (VALUES
    ('terms', $md$# Terms of Service

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** Replace every item in [SQUARE BRACKETS], have counsel approve the whole text, and delete this note before publishing.

These terms are an agreement between you and [COMPANY LEGAL NAME], [ENTITY TYPE AND PLACE OF INCORPORATION], of [REGISTERED ADDRESS] ("Product Exit", "we", "us"). They cover your use of the Product Exit website and services. By creating an account you accept these terms and the Privacy Policy. The [Acceptable Use Policy](/legal/acceptable-use) and the [Fees](/legal/fees) page are part of these terms.

## 1. What Product Exit is

Product Exit is a marketplace where software businesses are listed, bought and sold. We provide listings, search, messaging, offers and auctions, a deal room, document templates, a data room and related tools. We act as broker on the Escrow.com transaction for a deal.

We do not own the businesses listed. We are not the buyer or the seller, and we are not a party to the agreements between them. We are not an escrow agent, bank, lender, law firm, accountant, investment adviser or appraiser. [BROKER LICENSING AND REGULATORY STATUS IN EACH JURISDICTION WHERE THE SERVICE IS OFFERED]

## 2. Who can use it

- You must be at least [MINIMUM AGE] and able to enter a binding contract.
- If you act for a company or other organisation, you confirm that you have authority to bind it.
- [COUNTRY, SANCTIONS AND EXPORT-CONTROL ELIGIBILITY]

## 3. Your account

- Give accurate information and keep it up to date. Keep one account per person unless we agree otherwise.
- Keep your password and any two-factor codes secret. Tell us promptly if you think someone else has used your account. You are responsible for activity under your account to the extent the law allows.
- You must confirm your email address before taking actions that reach other members, such as publishing a listing, making an offer, bidding, sending a message or signing a non-disclosure agreement.
- We may require two-factor authentication for some actions, and we require it for our own administrators.

## 4. Listings

If you list a product, you confirm that:

- you own it, or have written authority to sell it, including its code, domain, brand, content and customer relationships that are described as included;
- the sale will not break a contract, licence or law, including privacy law that applies to your customers' data;
- everything in the listing, its metrics and its documents is accurate, complete and not misleading, and you will correct it if it changes;
- you will disclose material problems that a reasonable buyer would want to know about.

A listing must pass our publishing checklist, which includes proving control of a domain. We may require a listing to be reviewed before it goes live. We may reject it, ask for changes, remove it or restore it as a draft. Removing a listing declines its open offers and can cancel a deal that has not yet been fully signed. Later-stage deals are handled through the dispute process.

New listings may be shown to Pro buyers before everyone else. You can switch this off or end it early. A seller may require buyers to have a verified identity or proof of funds.

## 5. Verification badges and figures

Some listings and profiles show checks, for example identity verification, a background check, revenue imported from a payment provider, control of a domain or statistics about a code repository. A check covers only the specific thing it describes, at the time it was made. It is not a guarantee about a person or a business. Imported figures depend on the provider's data and our calculation methods, and some are estimates. Figures that are not marked as verified were supplied by the seller and we have not checked them.

Valuation estimates, reports, suggested price ranges, benchmarks and tips are automated or general information. They are not an appraisal, a promise of a price or financial advice.

You are responsible for your own investigation before you buy or sell. Get your own legal, tax and financial advice.

## 6. Confidential information

A seller may require a non-disclosure agreement before showing parts of a listing. An agreement signed on Product Exit is between the seller and the buyer. Information in a listing, a data room, a message or a deal room that is not public is to be used only to evaluate or complete the purchase, whether or not a separate agreement applies. Watermarks and view-only settings are deterrents and cannot prevent copying. [CONFIDENTIALITY OBLIGATIONS, DURATION AND EXCEPTIONS]

## 7. Offers and auctions

- An offer or counter-offer can be accepted, declined or countered by the side that did not make it. A buyer can withdraw an open offer. Offers expire at the time shown.
- When a price is accepted, a deal room opens. Other open offers on the listing are declined. Where a letter of intent is used, they stay open until it is signed, are then paused, and are declined if the deal proceeds.
- Bids cannot be withdrawn through the service. An auction can be extended when a bid arrives near its end. If the highest bid meets the reserve when the auction closes, a deal opens automatically. If it does not, the seller may accept the highest bid or send the bidder a counter-offer.
- [LEGAL EFFECT OF AN ACCEPTED OFFER OR WINNING BID, AND CONSEQUENCES OF NOT PROCEEDING]

## 8. Deals, agreements and letters of intent

- Where a letter of intent is used, it is non-binding except for the clauses it says are binding, such as exclusivity and confidentiality. Either party may walk away during that stage as the letter and the deal room allow.
- We generate template agreements from the terms of the deal. **They are drafts. They have not been approved by a lawyer for your sale and are not legal advice.** Check every term, including any text left in square brackets, and have your own lawyer review them before you sign.
- You sign by typing your name. You agree that this electronic signature, and electronic records, have the same effect as paper to the extent the law allows. [ELECTRONIC SIGNATURE AND CONSENT WORDING]
- A seller note, earnout, share sale or support commitment is an arrangement between the buyer and the seller. We may record schedules, send reminders and calculate measurements from connected data. We do not lend money, guarantee payment or collect payments between you under them.
- Marking a deal complete does not by itself transfer any asset or account. The seller transfers them under the agreements and the handover checklist, and the buyer checks them.

## 9. Escrow

Deal payments are handled by Escrow.com under Escrow.com's own terms. You need to agree to those terms and may need to complete its verification. Payment, acceptance, release and refund take place there. We show the status we receive. We do not hold the purchase money and cannot move it. To create the transaction we share the buyer's and seller's email addresses and the deal details with Escrow.com.

## 10. Disputes between members

Either party can raise an issue in the deal room, which pauses the deal on Product Exit. Our staff can then read the whole deal room. We may add notes, let the deal resume, cancel a deal that has not been funded, or refer a funded deal to Escrow.com. Escrow money is released or returned only through Escrow.com. We are not a court or arbitrator, and our decision about the deal's status on Product Exit does not decide your legal rights against each other.

## 11. Fees, plans and add-ons

The success fee, paid listing plans, featured placements, memberships, add-ons and their payment and refund rules are on the [Fees](/legal/fees) page. A deal's success fee rate is fixed when the deal opens. Subscriptions renew automatically until cancelled. Deleting your account does not cancel a subscription. Taxes are described on the Fees page. [LATE PAYMENT, SET-OFF AND STATUTORY WITHDRAWAL OR COOLING-OFF RIGHTS]

## 12. Dealing through Product Exit

If you meet a buyer or seller through Product Exit, you must not arrange the sale elsewhere to avoid fees or escrow. [NON-CIRCUMVENTION PERIOD, SCOPE AND REMEDY]

## 13. Reviews

After a completed deal, each party may review the other. Reviews are published once both have submitted or after a waiting period, and cannot be edited. The person reviewed may reply once and may report a review. We may hide a review that breaks our rules. Reviews are members' opinions, not ours.

## 14. Referrals

Referral rewards are described on the Fees page. We may hold, refuse or cancel a referral or reward, including where accounts appear to be connected, the deal is refunded or the rules are broken. You are responsible for any tax on a reward. [REFERRAL PROGRAM TERMS, CHANGES AND ENDING]

## 15. Services from third parties

Parts of the service depend on others, including Stripe, Escrow.com, Checkr, GitHub, Paddle and Lemon Squeezy. Their own terms apply when you use them. If you connect an account, you authorise us to read the data described when you connect it, and to keep reading it until you disconnect it or it is revoked. Disconnecting removes our stored access. Where you gave us an API key, also delete the key at the provider.

## 16. Your content

You keep ownership of what you upload or write. You give us permission to host, copy, format, translate and display it as needed to run and promote the service, including in search results, link previews, email digests, public records of sales and our partner API, subject to your confidentiality and visibility settings. [LICENCE SCOPE, DURATION, SUBLICENSING AND SURVIVAL AFTER DELETION]

By default a completed sale appears publicly without the business's name. The seller can show the name and price or hide the sale. A success story that features a deal is published only with the consent of both parties, and either can withdraw it.

## 17. Our content and software

The service, its software, design and brand belong to us or our licensors. You may use them only to use the service. The partner API may be used only with a key we issued and under its limits. [API TERMS]

## 18. Moderation, suspension and ending your account

- We may remove content or listings, hide reviews, limit features, or suspend an account where we believe these terms or the law have been broken, where there is a risk to others or to us, or where the law requires it. When we suspend an account we email the reason. To ask us to look again, contact support@productexit.com. [APPEAL PROCESS AND ANY LEGAL NOTICE REQUIREMENTS]
- You can ask to delete your account from the data page in your account. Cancel subscriptions and disconnect connected accounts first, because deletion does not do that for you. Also withdraw live listings and pending offers, finish or cancel open deals and, if you lead an auction, let it close or contact support. Deletion happens after a 14-day waiting period, and signing in again cancels it. Some records are kept, as the Privacy Policy explains.
- Obligations that by their nature continue, including payment, confidentiality, signed agreements and the sections on liability and disputes, survive.

## 19. Changes to the service and these terms

We may change or stop parts of the service. When we change these terms we publish a new version, and earlier versions remain available. For a material change we publish it at least 14 days before it takes effect, email members, and ask you to accept it before your next marketplace action. A change does not alter the fee already fixed on an open deal or an agreement you have already signed with another member.

## 20. Disclaimers

[WARRANTY DISCLAIMER, INCLUDING THAT THE SERVICE IS PROVIDED AS IS, NO GUARANTEE OF A SALE, AVAILABILITY OR ACCURACY, AND NON-EXCLUDABLE CONSUMER RIGHTS]

## 21. Limitation of liability

[EXCLUDED TYPES OF LOSS, LIABILITY CAP AND EXCEPTIONS THAT CANNOT BE LIMITED BY LAW]

## 22. Indemnity

[INDEMNITY BY MEMBERS, INCLUDING FOR INACCURATE LISTINGS, BREACH OF THESE TERMS AND DISPUTES BETWEEN MEMBERS]

## 23. Governing law and disputes with us

These terms are governed by the law of [GOVERNING LAW]. [COURTS OR ARBITRATION, VENUE, INFORMAL RESOLUTION, CLASS ACTION AND JURY WAIVERS IF ANY, AND CONSUMER CARVE-OUTS]

## 24. General

[ENTIRE AGREEMENT, SEVERABILITY, NO WAIVER, ASSIGNMENT, FORCE MAJEURE, NOTICES AND LANGUAGE]

## 25. Contact

[COMPANY LEGAL NAME], [REGISTERED ADDRESS]. Support: support@productexit.com. Legal notices: [LEGAL NOTICES EMAIL].
$md$),
    ('privacy', $md$# Privacy Policy

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** Replace every item in [SQUARE BRACKETS], have counsel approve the whole text, and delete this note before publishing.

This policy explains how [COMPANY LEGAL NAME], [REGISTERED ADDRESS] ("Product Exit", "we") handles personal data when you use Product Exit. We are the [CONTROLLER OR BUSINESS ROLE] for that data. Privacy contact: [PRIVACY CONTACT EMAIL]. [DATA PROTECTION OFFICER AND EU OR UK REPRESENTATIVE, OR STATE THAT NONE IS REQUIRED]

## 1. What we collect

**Account and profile.** Email address, display name, password (stored only as a one-way hash), first and last name, headline, description, skills, photo, time zone, currency and email preferences, and your acceptance of legal documents with the time, IP address and browser details.

**Security.** Sign-in session records, two-factor settings and recovery codes (stored encrypted or hashed), and failed sign-in attempts with the email address, IP address and browser details.

**Buyer information.** Buyer type, company name, description, budget, interests, revenue range, past acquisitions, website and LinkedIn links, saved searches, watchlist and invitations. If you ask for a proof-of-funds badge, the statement you upload and the resulting funds range.

**Seller information.** Products and listings, descriptions, images, video links, revenue, cost and traction figures, handover details, domain checks, and files in your data room.

**Verification.**
- Identity: Stripe collects your identity document and a selfie on its own page. We keep a session identifier, the status, any error code and when you were verified. We do not read or store your document images, date of birth or identity number from Stripe.
- Background check (United States): we send Checkr your first and last name, email address, our account identifier and work location. Checkr collects other details, including any Social Security number, on its own page. We keep Checkr's identifiers, the invitation link and the status of the check.

**Connected accounts.** If you connect Stripe, Paddle or Lemon Squeezy, we store an encrypted access token or API key and an account reference, and read subscription and billing records to calculate monthly figures such as revenue, customer counts and concentration. Those records can include your customers' identifiers while we process them. We store the calculated figures, not a list of your customers. If you connect GitHub, we store installation and repository details and statistics, and your GitHub account name if you prove it for a handover. We do not store your source code.

**Marketplace activity.** Offers, bids, messages and attachments, non-disclosure agreements and the name you signed with, data-room views, downloads and questions, deal records, signatures, handover notes, issues, reviews and reports.

**Payments.** Purchases, amounts, dates and Stripe identifiers. Card details are entered on Stripe's pages and we do not receive them. For deals, transaction status from Escrow.com.

**Referrals.** Your referral code, who referred you, hashed versions of the IP address and browser details recorded at signup (used to detect self-referral), rewards, payment references and any W-9 form you upload.

**Visitors without an account.** The email address and figures you enter to receive a valuation report, and your marketing choice. The email address you give to receive the weekly digest.

**Technical data.** We count listing views using a hash made from your IP address, browser details and a secret that changes each day. We do not store the raw IP address for this count. We record where a visit came from in broad categories. IP addresses and email addresses are used briefly to limit abuse. Our server logs record requests (such as the page path, status and timing). Our hosting provider processes IP addresses and request details to deliver and protect the site. If your browser reports a content security problem, we may log a sample of the report.

## 2. Information others can see

- **Public profile**, visible to anyone: your name, photo, headline, description, skills, verification badges, when you joined, deal history summary and ratings, reviews and your replies.
- **If you save a buyer profile**, its type, company name, description, budget, interests, revenue range, past acquisitions, links and any verified funds range also appear on your public profile.
- **Published listings** are public, apart from parts hidden behind a non-disclosure agreement. They can appear in search engines, link previews, our email digest and our partner API.
- **Completed sales** can appear publicly. By default the business name is left out. Category, business type, price and revenue ranges and similar facts are shown. The seller can show the name and price, or hide the sale.
- **Other members** see what you send or do with them. A seller sees who offered, bid, messaged, signed an agreement or opened data-room files, and summary buyer information. Sellers see only counts of buyers matched to or invited to a listing unless the buyer engages. Documents buyers open may be watermarked with their display name and the date. We do not show your email address to the other party on Product Exit.
- **Our staff** can see account details and what is needed to run the service, including uploaded proof of funds and W-9 forms (administrators), reported content, a whole deal room when an issue is raised, buyer enquiries on a listing in a managed sale (the assigned broker and administrators), and a data room when you agree to an assisted review.

## 3. How we use it

To create and secure accounts; run listings, searches, messaging, offers, auctions and deals; verify people and businesses; take payments; send service emails and notifications; send the digest, alerts and invitations according to your settings; match listings with buyers; provide seller analytics and valuations; prevent fraud and abuse; moderate content and handle issues; pay referral rewards; meet legal obligations; and understand and improve the service.

Some steps are automated: listing risk flags for staff review, referral fraud signals that hold a reward for review, matching, temporary sign-in lockouts and valuation estimates. [AUTOMATED DECISION-MAKING STATEMENT AND RIGHTS]

**Legal bases.** [LEGAL BASIS FOR EACH PURPOSE, INCLUDING CONTRACT, LEGAL OBLIGATION, LEGITIMATE INTERESTS AND CONSENT, WHERE THE LAW REQUIRES IT]

**Marketing email.** You can turn off optional emails in your settings or with the unsubscribe link. The weekly digest is on by default for members who have a buyer profile, saved search, watched listing, offer or bid, until they choose otherwise. Visitors confirm their address before receiving it. [CONFIRM THE LAWFUL BASIS FOR EACH MARKETING EMAIL]

## 4. Who we share it with

Service providers that process data for us, or that you deal with through us:

| Provider | What it does | Data involved |
|---|---|---|
| Cloudflare | Hosting and delivery of the site, and file storage (R2, an S3-compatible service) [CONFIRM THE CLOUDFLARE SERVICES USED] | Traffic to the site, including IP addresses; the data the site handles; uploaded photos and images, data-room files and account data exports |
| [DATABASE HOSTING PROVIDER] | Database | Account, marketplace and deal data, and files kept in the database |
| [ANY OTHER S3-COMPATIBLE STORAGE PROVIDER, OR DELETE THIS ROW] | File storage | Data-room files and account data exports |
| [EMAIL (SMTP) PROVIDER] | Sending email | Your email address and the content of emails to you |
| Stripe Identity | Identity checks | Our account identifier; the document and selfie you give Stripe |
| Stripe Billing | Payments, subscriptions and invoices | Name, email address, account identifier, purchases and payment details you give Stripe |
| Stripe Connect | Reading a seller's revenue, if connected | The authorisation and the seller's Stripe billing records |
| Escrow.com | Escrow for deals | Buyer and seller email addresses, deal reference, description, items and amounts, and what you give Escrow.com |
| Checkr | Background checks you start | The details described above |
| GitHub | Repository statistics and transfer checks, if connected | Authorisation, repository and account information |
| Paddle | Reading a seller's revenue, if connected | The seller's API key and billing records read with it |
| Lemon Squeezy | Reading a seller's revenue, if connected | The seller's API key and billing records read with it |
| Plausible | Cookieless visit statistics on public pages, when switched on | Page visits and technical details sent by your browser |

[CONFIRM WHICH PROVIDERS ACT AS OUR PROCESSORS AND WHICH AS INDEPENDENT CONTROLLERS, AND LINK THEIR PRIVACY TERMS]

We also fetch public exchange rates from the European Central Bank; no personal data is sent. When a seller asks us to fill in details from a website or check a domain, our server contacts that website or looks up its DNS records. A listing with a YouTube, Vimeo or Loom video loads the player from that company, which receives your IP address and may use its own cookies or storage under its own policy.

We may also disclose data to professional advisers, to authorities where the law requires, to protect people or our rights, and in a merger, financing or sale of our business. [CONFIRM]

**Sale or sharing of personal information.** [STATEMENT ON SALE OR SHARING AS DEFINED BY APPLICABLE LAW, INCLUDING CALIFORNIA]

**Data processing agreements.** [GDPR AND CCPA DATA PROCESSING AGREEMENT OR TERMS, IF REQUIRED]

## 5. International transfers

[COUNTRIES WHERE DATA IS PROCESSED AND THE TRANSFER SAFEGUARDS USED]

## 6. How long we keep it

| Data | How long |
|---|---|
| Listing view records with the daily visitor hash | About 30 days, after they are added into daily totals. The totals, without visitor hashes, are kept |
| Rate-limit counters | Until the limit window ends, then removed shortly after |
| In-app notifications | 90 days |
| Data export files | 7 days after they are ready |
| Proof-of-funds statement file | Deleted about 30 days after review. Until reviewed or replaced, it is kept. A verified range is valid for 90 days; the result is kept until the account is deleted |
| Unconfirmed digest signup | Deleted after about 30 days |
| Confirmed or unsubscribed digest address | Until a matching account is deleted, otherwise [RETENTION PERIOD] |
| Saved searches, watchlist, buyer profile, notifications, verification and reset records | Until you delete them where the service allows, or the account is deleted |
| Referral link cookie | 90 days |
| Sign-in cookie | Up to 30 days from the last renewal |
| Account details | Until deletion takes effect (see below) |
| Offers, bids, deals, agreements, signatures, messages, attachments, reviews | Kept after account deletion because other parties rely on them. [RETENTION PERIOD] |
| Listings and products that have been listed, with their files, data rooms and connections | Kept after account deletion. [RETENTION PERIOD] |
| Audit records, including failed sign-ins and legal acceptances with IP address | No automatic deletion today. [RETENTION PERIOD] |
| Billing, referral and tax records, including W-9 forms and signup hashes | No automatic deletion today. [RETENTION PERIOD] |
| Connected accounts (stored tokens, API keys and imported figures) | Access is removed when you disconnect or it is revoked; figures already imported are kept. Account deletion does not disconnect them. [RETENTION PERIOD] |
| Verification results, provider identifiers and two-factor records | Not removed automatically by account deletion. [RETENTION PERIOD] |
| Valuation report requests, email send records and expired session records | No automatic deletion today. [RETENTION PERIOD] |
| Server and hosting logs, and backups | [LOG AND BACKUP RETENTION PERIODS] |

**Account deletion.** You can request deletion when you have no live listing, open deal, pending offer or leading bid. After 14 days (signing in again cancels it) we replace your email address and name with placeholders, remove your password, profile text and photo, delete your saved searches, watchlist, buyer profile, proof of funds, notifications and digest signup, end your sessions, and delete products that were only drafts or never listed. Records in the table above can remain, and some can still identify you, such as a signature or a message. Deletion does not cancel a subscription or disconnect connected accounts, so do both first.

## 7. Cookies and browser storage

- A sign-in cookie that keeps you logged in.
- If you arrive through a referral link, a cookie named "ref" that remembers the referral code for 90 days.
- Browser storage that keeps tabs signed in consistently, remembers that you closed the cookie notice, and temporarily holds items such as an email confirmation link, a valuation you entered or the page to return to.

Our visit statistics do not use cookies. See the [Cookie Policy](/legal/cookies). [CONSENT REQUIREMENTS FOR THE REFERRAL COOKIE AND THIRD-PARTY VIDEO PLAYERS]

## 8. Your choices and rights

In your account you can edit your profile, change email preferences, disconnect connected accounts, request a data export (once in 24 hours) and request deletion. The export contains your main account records and files; it does not contain everything we hold, so ask us for anything else.

Depending on where you live you may have rights to access, correct, delete, restrict or object to processing, move your data, withdraw consent, opt out of certain uses and complain to a regulator. Contact [PRIVACY CONTACT EMAIL]. [RIGHTS BY JURISDICTION, IDENTITY CHECKS, AUTHORISED AGENTS, RESPONSE TIMES, APPEALS AND SUPERVISORY AUTHORITY]

## 9. Security

We use measures such as hashed passwords, encryption of stored connection credentials, short-lived access tokens, optional two-factor authentication, access checks and audit records. No service is completely secure. [BREACH NOTIFICATION AND ANY ADDITIONAL SECURITY COMMITMENTS]

## 10. Children

Product Exit is not intended for anyone under [MINIMUM AGE]. [CHILDREN'S DATA STATEMENT]

## 11. Changes

We publish a new version when this policy changes and keep earlier versions available. For a material change we give notice before it takes effect. Effective date: [EFFECTIVE DATE].
$md$),
    ('acceptable_use', $md$# Acceptable Use Policy

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** Replace every item in [SQUARE BRACKETS], have counsel approve the whole text, and delete this note before publishing.

This policy applies to everyone who uses Product Exit, provided by [COMPANY LEGAL NAME]. It is part of the [Terms of Service](/legal/terms).

## Listings

Do not:

- list a product, domain, brand, codebase or account that you do not own or have authority to sell;
- misstate or hide revenue, costs, customers, users, traffic, ownership, liabilities or why you are selling;
- manipulate figures that are imported or verified, for example with artificial transactions, or connect an account that does not belong to the product;
- upload content that infringes copyright, trade marks, trade secrets or other rights;
- list a business that is unlawful, or is in a prohibited category: [PROHIBITED BUSINESS CATEGORIES];
- offer personal data for sale, or transfer it in a way privacy law does not allow.

## Identity and verification

Do not:

- impersonate a person or organisation, or give false identity details;
- upload forged or altered bank statements, proof of funds or other documents;
- share, sell or lend your account, or create new accounts to get round a suspension or removal.

## Offers, auctions and deals

Do not:

- make offers or bids you do not intend or are not able to honour;
- bid on your own auction through another account, or arrange with others to move a price;
- create offers, reviews, referrals or accounts to mislead others or to collect rewards you have not earned;
- arrange a sale outside Product Exit to avoid fees or escrow after meeting through it;
- ask another member to pay outside the Escrow.com transaction opened for the deal.

## Confidential information

Do not:

- disclose or misuse information received under a non-disclosure agreement, in a data room or in a deal room;
- remove or obscure watermarks, or get round view-only or visibility settings;
- contact a seller's customers, staff or suppliers about the business without the seller's permission;
- use what you learn to copy or compete unfairly with the business.

## Messages and reviews

Do not:

- harass, threaten, discriminate against or abuse anyone;
- send spam, advertising or unsolicited bulk messages;
- send malicious files or links, or try to obtain passwords or payment details;
- post reviews that are false, bought, exchanged for favours, retaliatory or about something other than the deal;
- publish another person's private information.

## The service and its data

Do not:

- access an account, listing, file or system you are not allowed to;
- probe, scan or test our security without written permission. [SECURITY RESEARCH AND DISCLOSURE POLICY]
- get round rate limits, access controls, early access or paid features;
- scrape or bulk-copy the service. Partners use the partner API with a key we issued, and must not share it;
- disrupt the service, upload malware, or use it for any unlawful purpose.

## Reporting a problem

You can report a listing, a message or a review about you from the relevant page, raise an issue in a deal room, or email support@productexit.com. Report intellectual property complaints to [IP COMPLAINTS CONTACT AND REQUIRED NOTICE DETAILS].

## What we may do

We check listings with automated signals and may review them. If we believe this policy has been broken we may remove a listing or message, hide a review, hold or cancel a referral reward, limit features, cancel an early-stage deal, or suspend an account. We may report unlawful conduct to the authorities. [APPEAL PROCESS]
$md$)
) AS d (kind, body)
WHERE NOT EXISTS (SELECT 1 FROM legal_documents x WHERE x.kind = d.kind AND x.published_at IS NULL);
