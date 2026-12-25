-- The Privacy Policy with the Android app in it: what it keeps on the device,
-- and Google's part in the download. Everything else is the text of 100.
--
-- Written without counsel. Same rules as 095: an UNPUBLISHED draft whose note
-- blocks publishing until an admin deletes it at /admin/legal, and a draft an
-- admin saved (created_by set) is left alone.
INSERT INTO legal_documents (kind, version, body_markdown, effective_at, requires_reacceptance)
SELECT n.kind,
       (SELECT COALESCE(max(version), 0) + 1 FROM legal_documents x WHERE x.kind = n.kind),
       n.body, now() + interval '30 days', false
  FROM (VALUES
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
- Android app: it keeps your sign-in on the device, encrypted with a key held in the Android Keystore, and files you open from a listing or a message only until you sign out or next start the app. It uses a photo or file only when you choose to add one. It contains no advertising identifiers, trackers or third-party analytics.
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
- **Google.** If you download the Android app from Google Play, Google handles that download, and any crash or performance reports your device is set to share with it, under its own privacy policy.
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
