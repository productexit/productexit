# Regulatory position: briefing for counsel (launch item L-5)

**Status:** draft for counsel, 2026-12-03. Not legal advice. It was written by the engineering side to make counsel's review fast. Every statement about how the product works cites the code that does it. Statements about the law are what we found in public sources (linked). Where sources disagree or we couldn't confirm something, the text says so. Counsel decides; section 7 lists the decisions.

**Scope.** Product Exit is a US-oriented online marketplace for buying and selling software and SaaS businesses (asset sales and, optionally, share sales). Four topics are open under L-5: business-broker licensing (with the securities angle of share sales), money transmission, sanctions, and tax reporting on referral rewards. Section 6 briefly lists other points counsel should see.

---

## 0. How money and roles work today (facts from the code)

| Flow | Who moves the money | Code |
|---|---|---|
| Purchase price | Buyer pays **Escrow.com**. Escrow.com releases the money to the seller after the inspection period. Product Exit never receives, holds or directs the purchase price. | `server/internal/service/escrow.go` (`Start`, `markReleased`, `markRefunded`), `server/internal/escrowcom/` |
| Success fee | Added to the Escrow.com transaction as a `broker_fee` item, paid by the seller, and disbursed to Product Exit **by Escrow.com** on release. Product Exit is the transaction's **broker** party. The rate is fixed on the deal when it opens (`deals.fee_bps`). | `escrow.go` (`BrokerFeeCents: fee`), `service/offers.go` (`dealTerms.forListing`), migration 075 (default 1.5%) |
| Escrow.com's own fee | Paid by buyer, seller or split, per `platform_settings.escrow_fee_payer`. | `escrow.go` |
| Seller note (deferred part of the price) | Buyer pays the seller **directly**, off-platform, on a schedule. Both parties only *confirm* each instalment in the deal room. Escrow covers only the upfront part (`Deal.EscrowCents()`). | `service/deal_structures.go` (`ProposeSellerNote`, `AcceptSellerNote`, `CountersignSellerNote`, `ConfirmInstallment`) |
| Earnout | Measured from revenue data; paid buyer to seller **directly**; parties confirm. | `deal_structures.go` (`ProposeEarnout`, `measureEarnouts`, `ConfirmMeasurement`) |
| Fee on a seller note | The whole success fee is collected at closing through Escrow.com, from the part paid then, which must be at least twice the fee. Only notes agreed before that rule have a fee invoiced **to the seller** through Product Exit's own Stripe account after completion, and only if `platform_settings.seller_note_fee_billing` is on (off by default). | `deal_structures.go` (`billFeeReceivables`), migration 051 |
| Broker-fee invoices | A *paid* invoice (a tax document, not a second charge) for a fee already collected via Escrow.com, only if `broker_fee_invoicing` is on (off). | `service/broker_fee.go` |
| Subscriptions, listing plans, featuring, add-ons | Users pay Product Exit for its own services through **Stripe Billing**. Product Exit is the merchant. | `service/billing.go`, `internal/stripebilling/` |
| Referral rewards | 20% (`referral_reward_bps` = 2000) of the success fee on a completed deal by a referred, KYC-verified seller. Held 14 days, then approved. An admin pays it **off-platform** (PayPal, Wise, etc.) and records the reference. | `service/referrals.go` (`PayReward`), `repos/referrals.go` (`CreateRewardForDeal`), migration 046 |
| Referred seller's perk | One free featured week (an entitlement, not money). | `service/referrals.go` (`grantReferralPerk`) |

What Product Exit does on the deal itself: it hosts listings, NDAs, offers, auctions and counter-offers. It generates the agreements (asset purchase, IP assignment, share purchase, LOI, seller note, earnout, non-compete). It records e-signatures, runs the handover checklist, and opens the Escrow.com transaction. Templates live in `service/agreement_text.go`. Signature records are covered in AGENTS.md under "Signatures".

Two paid services are closer to traditional brokerage:

- **Managed sale.** An admin assigns a named broker to a listing. That broker sees the seller's Studio and the buyer inquiries. A `managed_fee_bps` rate can override the plan fee. See `service/addons.go` (`SetManagedTerms`, `BrokerView`).
- **Assisted due-diligence review.** A reviewer reads the data room with the seller's consent. See `addons.go` (`RequestDDReview` and the functions after it).

How the documents describe us: the draft Terms (migration 076, L-1, not yet published) say Product Exit is "a venue", "not a party", "never hold[s] the purchase money", is "the broker" on the Escrow.com transaction, and is not "an escrow agent, bank, money transmitter … or business broker acting for either side" (clauses 1.2–1.4).

---

## 1. Business-broker licensing

### How the product works
- The success fee is **transaction-based**: it is paid only when a sale completes, and it is a percentage of the price.
- The platform does more than list. It matches (`service/matching.go`: sellers invite matched buyers), runs auctions, generates the deal documents, and runs closing.
- Platform staff do not negotiate for either side. The **managed sale** is the exception: a named broker works a listing for the seller at a negotiated fee.
- Sales can include assets that are or touch real property. Office leases are rare for software businesses, but a lease assignment is possible.

### Relevant regimes and open questions
1. **State real-estate licensing of business brokers.** Roughly 15–17 states treat brokering the sale of a business as real-estate brokerage, or require a separate business-broker licence or registration. Public lists disagree.
   - BizBuySell lists Alaska, Arizona, California, Colorado, Florida, Georgia, Idaho, Illinois (registration-only), Minnesota, Nebraska, Nevada, Oregon, South Dakota, Utah and Washington.
   - Swyft Filings lists Michigan, Wisconsin and Wyoming instead of Minnesota and Washington.
   - Nevada adds a business-broker permit on top of a real-estate licence. Illinois regulates business brokers through its securities department.
   - Several states trigger licensing mainly when real estate or a lease is part of the sale.

   We did not verify this against the statutes. **Counsel to confirm the list** and, in each state, whether the trigger is (a) any business sale, (b) only sales with real estate or a lease, or (c) "business opportunity" sales.
   Sources: [BizBuySell](https://www.bizbuysell.com/learning-center/article/business-broker-licenses-certifications/), [Swyft Filings](https://www.swyftfilings.com/broker-license), [Website Closers](https://www.websiteclosers.com/resources/does-it-really-matter-that-business-brokers-are-not-licensed/).
2. **Does a self-serve online venue fall in?** Real-estate broker statutes usually cover anyone who, *for compensation*, "negotiates", "offers", "lists" or "solicits" a sale for another person. Transaction-based compensation is the factor most often cited.
   - **Question:** does a platform that takes a success fee but does not negotiate for either party meet the definition in the listed states? Is there a "publisher/venue" or "online listing service" exemption in any of them? Does the managed sale change the answer for those listings?
   - **Question:** is the answer different for software-only businesses with no real property and no lease, for example where the statute says "business opportunity" and a SaaS business counts?
3. **What comparable platforms say** (public statements only):
   - **Flippa** Terms of Service: "Flippa does not act as an agent for the buyer or seller", "is not a party to this contract", "is not an escrow service and does not hold property", "is not a payment provider", "is not an auctioneer". It charges a success fee, and separately offers "broker partners" ([flippa.com/terms-of-service](https://flippa.com/terms-of-service), read 2026-12-03).
   - **Acquire.com** presents itself as a marketplace where sellers "don't need a broker". It also sells "Guided by Acquire", an advisor-led service with an in-house M&A advisor. We did not find a statement in its terms about broker licensing ([help.acquire.com](https://help.acquire.com/buyer-faqs-1), [acquire.com/guided-by-acquire](https://acquire.com/guided-by-acquire/)).
   - **Empire Flippers** describes itself as a brokerage and runs brokered, vetted listings. We did not review its licensing statements, so counsel should check them if relevant.
   - What we take from this: the self-serve players disclaim agency and party status, and keep the "broker" service as a separate, opt-in offering. That matches our managed sale.

### Securities angle: share sales, seller notes and earnouts
- **Share sales exist in the product.** A seller can accept `share` as a sale type (`DealStructuresService.SetSaleTypes`). Share deals use the `share_purchase` agreement and always go through an LOI (`openDeal` in `service/offers.go`, `models.AgreementKindsFor`). The share-purchase blank `[NUMBER AND CLASS OF SHARES, AND THE PERCENTAGE OF THE COMPANY THEY REPRESENT]` (`service/agreement_fields.go`) means the product **does not stop a minority-stake sale**.
- Selling shares in a private company is a securities transaction. Taking transaction-based compensation for effecting it is the classic sign of "broker" activity under Exchange Act §15(a).
- **Federal M&A broker exemption.** Exchange Act §15(b)(13) was added by the Consolidated Appropriations Act, 2023 (Div. AA, §501) and took effect March 29, 2023. It replaced reliance on the SEC's January 31, 2014 M&A Brokers no-action letter (amended February 4, 2014). Law-firm summaries list these conditions:
  - The target is an "eligible privately held company": no Exchange Act registered class and no §15(d) reporting, and in the fiscal year before engagement, EBITDA under $25M and/or gross revenues under $250M (the "and/or" reading is Jones Day's, so check the statute text).
  - The buyer acquires **control** and will be **active in management** after the sale.
  - The broker does not take custody of funds or securities, does not arrange or provide **financing**, does not bind a party, and does not deal with shell companies (other than business-combination shells) or public offerings.
  - Disclosure and consent are required when the broker represents both sides.
  - Bad actors are excluded.
  - **It is federal only** and does not preempt state law. Many states have adopted M&A-broker exemptions (the NASAA model), but not all.

  Sources: [Jones Day](https://www.jonesday.com/en/insights/2023/01/new-law-exempts-ma-brokers-from-sec-registration), [Sidley](https://sidley.com/en/insights/newsupdates/2023/03/us-congress-exempts-certain-merger-and-acquisition-brokers-from-sec-broker-dealer-registration), [Troutman (Locke Lord)](https://www.troutman.com/newsandevents/publications/2023/03/new-federal-statutory-broker-exemption), [Foley Hoag 2026](https://foleyhoag.com/news-and-insights/publications/alerts-and-updates/2026/july/the-m-a-broker-exemption/).
- **Where the product sits against those conditions:**
  - *No custody:* met, because Escrow.com holds everything.
  - *Control and active management:* **not enforced**. Minority stakes are possible and there is no buyer attestation.
  - *No financing:* Product Exit lends nothing. It does generate and track a **seller note**, which is seller financing. Counsel to say whether that counts as "arranging financing".
  - *Both sides:* Product Exit is paid by the seller only. Counsel to say whether the platform "represents" anyone at all.
- **Seller notes as securities.** A promissory note from buyer to seller is presumptively a security under *Reves v. Ernst & Young* unless it bears a family resemblance to a commercial note. A note given to finance the purchase of a business is usually treated as commercial, but counsel to confirm. Earnouts tied to the business's revenue are usually treated as contingent purchase price, not securities. Counsel to confirm that too.

### Options
- **A. Venue position (recommended for launch).**
  - Self-serve marketplace; no negotiation for either party; agency disclaimed.
  - Success fee kept, described as a platform fee for the venue and closing tools.
  - Managed sales offered only through a **licensed partner broker**, or only in states where counsel is satisfied. Disclosed as a separate service.
  - Share sales limited to the M&A-broker conditions (see below), or disabled until counsel is satisfied.
- **B. Licence.** Obtain a real-estate or business-broker licence in the listed states, starting with CA and FL. This takes months and needs a designated broker of record.
- **C. Change the fee model** in licensing states: a flat listing fee instead of a success fee. Revenue cost; weakens the "transaction-based" factor.

### Recommended position and the engineering it implies
Option A, with counsel's state list. Engineering, **not built** (each is behind a counsel decision):

1. **Platform toggle for share sales**: `platform_settings.share_sales_enabled`, checked in `SetSaleTypes` and `parseSaleType`. Default per counsel. *About 0.5 day with tests.*
2. **Share-sale guardrails for §15(b)(13):**
   - The buyer attests that they will acquire control and be active in management (recorded with `recordSignature`).
   - 100% of shares, or a control threshold, enforced on the `shares_sold` field. Today it is free text, so it would need structured percent and class fields.
   - A seller attestation that the company is not SEC-reporting and is under the EBITDA/revenue thresholds.

   *About 2–3 days.*
3. **State gate for managed sales**: refuse or route a managed sale when the seller or the business is in a licensing state that counsel names (`platform_settings.managed_sale_blocked_states`). That needs a **state of residence**, which signup doesn't collect today (country only, `service/eligibility.go`). *About 1–2 days including a profile field.*
4. **Copy** (L-1 owns the Terms): reconcile Terms 1.3 ("acts only as the broker" on Escrow.com) with 1.4 ("not … a business broker acting for either side"). Escrow.com's own role name is "broker". Counsel to choose wording that keeps Escrow.com's label without admitting brokerage under state law.

---

## 2. Money transmission

### Why Product Exit is outside it today
- **Purchase money:** Escrow.com, operated by Internet Escrow Services, Inc., holds it. It is a licensed escrow company: California DFPI escrow licence 9631867, plus other state licences ([escrow.com/escrow-licenses](https://escrow.com/escrow-licenses), [DFPI list](https://dfpi.ca.gov/regulated-industries/escrow-law/online-escrow-companies/)).
  - Product Exit calls the Escrow.com API as the broker party to **create** a transaction from the deal's terms (`escrow.go Start`).
  - It **mirrors** the transaction's state (`RunSyncer`, webhooks only trigger a re-fetch).
  - It never instructs a disbursement. Buyer and seller agree, pay, ship, receive and accept on Escrow.com.
- **Success fee:** disbursed to Product Exit by Escrow.com on release. That is the receipt of Product Exit's own revenue, not acceptance of value for transmission to another person.
- **Federal definition:** a "money transmitter" accepts currency or value from one person and transmits it to another person or location (31 CFR 1010.100(ff)(5)). Status is "facts and circumstances" with no minimum amount ([FinCEN FIN-2014-R009](https://www.fincen.gov/sites/default/files/shared/FIN-2014-R009.pdf), [FIN-2013-R002](https://www.fincen.gov/sites/default/files/shared/FIN-2013-R002.pdf)). With no acceptance of the buyer's funds, we believe neither the federal definition nor the state definitions are met. We are not relying on the payment-processor exemption, which needs the processor to touch the funds.

### What must stay true in the code (invariants for counsel to approve)
1. Product Exit never receives the purchase price, a seller-note instalment or an earnout payment into its own accounts. `ConfirmInstallment` and `ConfirmMeasurement` only record confirmations. **Any "pay through Product Exit" feature for notes or earnouts would break this.**
2. Disbursement decisions are made on Escrow.com by the parties. Product Exit **mirrors** state (`markReleased`, `markRefunded`) and never calls a release or refund endpoint. A dispute outcome `refer_to_escrow` leaves money with Escrow.com's process (`DealService.ResolveDispute`, AGENTS.md "Disputes").
3. Stripe is used only for Product Exit's **own** charges, as merchant of record (subscriptions, plans, featuring, add-ons, the seller-note fee). No Stripe Connect payouts to users. The Stripe Connect integration is **read-only OAuth** for revenue import (`internal/stripeconnect`, `scope=read_only`), not money movement.
4. Referral rewards are paid from Product Exit's own funds as **Product Exit's expense** (a share of its own fee), not money passed through from a user.

### Edges for counsel
- **Seller-note fee invoicing** (`billFeeReceivables`, older notes only): Product Exit invoices the seller for its own fee. That is its own receivable, so it is not transmission. Counsel to confirm that the fee on deferred consideration is not "brokerage compensation" that changes the licensing analysis.
- **Broker-fee invoices** (`billBrokerFees`) are paid-status documents with no money movement.
- **Referral rewards** are paid by Product Exit to the referrer, so they are payments, not transmission. Cross-border payouts through PayPal or Wise are those providers' regulated activity.
- **Proof of funds** uploads are documents only.

**Recommended position.** Not a money transmitter. Record the four invariants above in the engineering docs (AGENTS.md already states "Product Exit never holds funds") and have counsel sign off on them. No engineering required.

---

## 3. Sanctions (OFAC) and export controls

### Controls before L-5
- Signup collects a **country of residence** (ISO alpha-2) and an **18+ / eligibility attestation**. See migration 058 and `signupEligibility` in `service/eligibility.go`. A sanctioned country can create an account and browse. This is deliberate.
- `openDeal` refused a deal when either party had **no country** or a country on a **hard-coded** list: CU, IR, KP, SY (`models/country.go`). The refusal was audited as `deal.sanctions_refused` on a separate connection, so the record survives the rollback. A refused auction is ended (`service/auctions.go`).
- No screening at offer, bid, counter-offer or escrow start. No screening of referral payouts.
- The country **cannot be changed by the user** after signup. There is no endpoint, only `repos.SetSignupEligibility` at signup. Accounts created before migration 058 have no country, and those users cannot open deals until support sets one by hand.

### Built in this change (L-5 engineering)
- **The list is a platform setting**: `platform_settings.sanctioned_residence_countries` (migration 080, shipped as `["CU","IR","KP","SY"]`). It is read on every check (`loadSanctionedCountries` in `service/eligibility.go`).
  - **Fails closed.** A missing, unreadable or empty value uses `models.DefaultSanctionedCountries`. Invalid codes are dropped and the defaults added. Each fallback is logged as an error.
  - Counsel's list can change with an SQL update and no release. There is no admin UI yet.
- **Checked wherever someone enters a deal or is paid:**

  | Step | Who is screened | Code | Audit action / stage |
  |---|---|---|---|
  | Offer | the buyer | `OfferService.MakeOffer` | `sanctions.refused` / `offer` |
  | Counter-offer (either side), counter to a high bid | the actor | `OfferService.Counter`, `CounterHighBid` | `sanctions.refused` / `counter_offer` |
  | Bid | the bidder | `AuctionService.PlaceBidIn` | `sanctions.refused` / `bid` |
  | Deal opens (accepted offer or counter, auction close, high-bid acceptance) | both parties | `openDeal` → `screenDealParties` | `deal.sanctions_refused` / `deal_open` |
  | Escrow start, the step before money moves | both parties, **re-screened** in case the list changed after the deal opened | `EscrowService.Start` | `deal.sanctions_refused` / `escrow_start` |
  | Referral payout | the referrer | `ReferralService.PayReward` | `sanctions.refused` / `referral_payout` |

  Browsing, signup, messaging and Studio drafts are not blocked. Tests: `TestSanctionedCountriesSettingFailsClosed`, `TestSanctionsCheckedAtOfferBidAndEscrow`, `TestScreenDealPartiesRefusesAndAudits`, `TestReferralRewardLifecycle`.

### Changes in the law that affect the list
- **Syria:** Executive Order 14312 (June 30, 2025) revoked the Syria sanctions program. OFAC removed the Syrian Sanctions Regulations from the CFR on August 25–26, 2025, and Congress repealed the Caesar Act on December 18, 2025. Some Assad-linked persons remain designated under a list-based program (PAARSS). Syria is therefore **no longer under a comprehensive embargo**, although export controls (EAR) and SDN listings still apply.
  - We kept SY in the shipped list so behaviour does not change without counsel. **Counsel to decide whether to remove it.**
  - Sources: [OFAC Syria page](https://ofac.treasury.gov/sanctions-programs-and-country-information/syria-related-sanctions), [OFAC FAQ topic 1571](https://ofac.treasury.gov/faqs/topic/1571), [OFAC recent action 2025-08-25](https://ofac.treasury.gov/recent-actions/20250825), [Covington](https://www.cov.com/en/news-and-insights/insights/2025/07/us-lifts-comprehensive-sanctions-against-syria-and-paves-the-way-for-modifications-to-applicable-export-controls).
- **Regions that a country list cannot capture:** Crimea, and the so-called Donetsk and Luhansk People's Republics, are comprehensively sanctioned (EO 13685, EO 14065). They sit inside UA (or are claimed by RU), so a UA resident is not refused today. We did not re-verify the current status of these programs in this pass; counsel should confirm.
- **Russia and Belarus** are under broad but not comprehensive sanctions. Russia also has bans on certain services (for example, IT consultancy and software services to persons in Russia under the 2024 determinations under EO 14071), which may bear directly on **selling software businesses to Russian buyers**. Counsel to say whether RU and BY go on the list.

### What we can rely on from partners
- **Escrow.com** verifies the identity of every customer before a transaction. That is industry practice and in its published process. We could not find a public statement that it screens against the SDN list, though a licensed escrow/MSB is expected to. **Ask Escrow.com in writing** whether it screens buyer, seller **and broker** against OFAC lists, and whether we may rely on that.
- **Stripe Identity** verifies a document and a selfie. It is **not** a sanctions screen of the person for our benefit. Stripe screens its own customers (Product Exit) and payments on our account. It does not screen our users on our behalf.
- **Payout providers** (PayPal, Wise) screen their own transfers.
- What Product Exit must own: a sanctioned person can still message, sign NDAs, see data rooms and negotiate before Escrow.com ever sees them. Those are "services" under OFAC rules, so they are our responsibility.

### Recommended program (beyond the country list)

| # | Control | Engineering estimate |
|---|---|---|
| S1 | Keep the residence list as a setting (done). Counsel sets the content, including SY, RU and BY. | done; content is an SQL update |
| S2 | **SDN / Consolidated List screening of parties** at signup (soft, for review), deal open and escrow start (hard), and referral payout (hard). Name + DOB/country match against OFAC SDN + non-SDN lists through a vendor (e.g. ComplyAdvantage, Sanctions.io, OpenSanctions/yente self-hosted), or the free OFAC list with fuzzy matching. Potential matches go to a staff review queue (`staff_tasks`). Re-screen on list updates. | 5–8 days with vendor, queue, tests |
| S3 | **Region-level eligibility:** collect a state/province at signup and on profile (also needed for broker licensing, section 1). Refuse Crimea, DNR and LNR as region codes (ISO 3166-2 UA-43, UA-14, UA-09 and the Sevastopol code). | 1–2 days |
| S4 | **IP geolocation as a signal:** The site runs on a droplet without Cloudflare's proxy, so this needs a GeoIP database or service. Log the country of signup and of deal or escrow actions. Block or flag when the IP is in a listed jurisdiction. Sign-in is not blocked, because travellers and VPN users exist; offer, bid and escrow from a listed IP are refused. | 1–2 days |
| S5 | **Let users correct their country**, with an audit trail and a re-screen. Today only support can, by SQL. | 1 day |
| S6 | **Records:** OFAC requires keeping transaction records for **5 years** (31 CFR 501.601, extended to 10 years under the 2024 statute-of-limitations change; counsel to confirm). The `audit_log` rows `deal.sanctions_refused` and `sanctions.refused` must be kept that long, so check the retention table in the Privacy Policy (L-1). Add a written **sanctions policy**: who reviews matches, escalation, blocking and reporting obligations (reports of blocked property within 10 business days), and a yearly review of the list. | policy only |
| S7 | Admin UI for the setting. | 0.5 day |

---

## 4. Tax reporting on referral rewards

### What a reward is (from the code)
- **Cash.** `referral_rewards.amount_cents` = success fee × `referral_reward_bps` (20%), in the deal currency (`repos.CreateRewardForDeal`). It is created only for a completed deal by an active referral of a **KYC-verified** seller, held 14 days (`referral_hold_days`), approved by `RunApprover`, and then **paid by an admin off-platform** (PayPal, Wise; `PayReward` records the reference). Refunds void it.
- **The referred seller's perk** is a free featured week: a non-cash service entitlement (`grantReferralPerk`).
- **Existing W-9 gate.** `PayReward` refuses a payout when the referrer's payouts in the calendar year **plus this one** would exceed `platform_settings.referral_w9_threshold_cents` (60000, i.e. $600), unless a W-9 is on file (`referral_tax_forms`, uploaded by the user with a step-up second factor, readable only by admins). Below the threshold, no tax form is required.

### Law (as we found it)
- **Form 1099-NEC / 1099-MISC threshold:** the One Big Beautiful Bill Act (P.L. 119-21, §70433) raised it from $600 to **$2,000 for payments made after December 31, 2025**, indexed for inflation from 2027. Sources: [Sovos](https://sovos.com/regulatory-updates/trr/one-big-beautiful-bill-raises-1099-reporting-thresholds/), [RSM](https://www.rsmus.com/insights/tax-alerts/2025/tips-navigating-obbba-new-changes-us-tax-reporting-withholding-rules), [CPA Practice Advisor](https://cpapracticeadvisor.com/2025/07/30/one-big-beautiful-bill-act-changes-1099-thresholds/165863/), [Carnegie Mellon tax office](https://www.cmu.edu/finance/taxation/guidelines/1099-reporting-threshold.html). We found no IRS primary source in this pass, so counsel or the accountant should confirm. State thresholds may differ.
- **Which form:** a referral fee paid to a non-employee for services is typically **1099-NEC**. A prize or award that is not for services is **1099-MISC** (box 3). **Counsel or the accountant to classify.**
- **Backup withholding** (24%) applies to reportable payments when the payee has not provided a correct TIN. Collecting the W-9 **before** the first payout avoids having to withhold later in the year once the threshold is crossed.
- **Non-US referrers** give a **W-8BEN** (individual) or W-8BEN-E (entity) instead of a W-9. Payments to a foreign person for services performed outside the US are generally not US-source and not reportable on a 1099. Payments that are US-source may need Form 1042-S and 30% withholding unless a treaty applies. **The product accepts only a "W-9" upload today** and has no W-8 path.
- **1099-K for sellers:** Product Exit takes no payment for the sale. Escrow.com, not Product Exit, would be any third-party settlement organisation, and whether Escrow.com issues 1099-Ks is for Escrow.com to say. Stripe issues 1099-Ks only to its own connected accounts, and we have none. OBBBA restored the 1099-K threshold to $20,000 and 200 transactions. Sellers' own tax on a business sale is their matter, and the Terms say Product Exit gives no tax advice.

### Gaps
1. **The threshold setting is $600.** It is conservative under the new law and only makes us ask for W-9s earlier, so leaving it is safe. Counsel may set `0` (always collect before the first payout; recommended, see below) or `200000`.
2. **No W-8 path.** A non-US referrer above the threshold can only upload a "W-9", which is wrong for them.
3. **The W-9 is stored as a raw file in Postgres** (`referral_tax_forms.data`, BYTEA). It contains an SSN or TIN. It is admin-only, but it is not encrypted at the application layer, unlike integration secrets (`integrations.Store.Seal`). It is also included in database backups.
4. **No 1099 production.** The yearly 1099 is prepared by hand from the paid rewards (`RewardsByStatus`, `paid_at`). Rewards in non-USD currencies are summed as cents with no conversion (`RewardTotals`, `PaidThisYearCents`).
5. The **free featured week** is a non-cash benefit to the *referred* seller. It is probably de minimis or a price reduction, but counsel to confirm that it needs no reporting.

### Recommended position
- Treat rewards as reportable 1099-NEC income for US persons once the year's payments reach the current threshold ($2,000 for 2026).
- Require a **tax form before any payout**: set `referral_w9_threshold_cents` to `0`. That is an SQL update, but it is counsel's call, so it was not changed here.
- Accept **W-9 or W-8BEN/W-8BEN-E**. Engineering: a `form_type` column and an admin confirmation step. *About 1 day.*
- Encrypt stored tax forms with the settings key, or move them to the blob store with envelope encryption. *About 1 day.*
- Add an **annual 1099 export** for the accountant (US payees, USD-converted, with TIN status). *About 1 day.*
- Better still: move payouts to a vendor that collects W-9/W-8, validates TINs and files 1099s (for example, Stripe Connect Express payouts with Stripe Tax forms, Trolley or Tipalti). That removes TIN storage from our database. *3–5 days.*
- Payouts are already screened for sanctions (section 3).

---

## 5. What the L-5 code change does not do (and why)

| Not built | Why |
|---|---|
| SDN name screening (S2), regions (S3), IP geolocation (S4) | Need a vendor choice, a profile field and counsel's list. Estimated above. |
| Share-sale toggle and guardrails, licensing-state gates | They depend on counsel's answers in section 1. |
| W-8 path, tax-form encryption, threshold change | Substantial features or counsel's decisions (section 4). |
| Removing SY or adding RU/BY | Counsel's decision. The list is now an SQL update. |
| Terms and Privacy text | Owned by L-1. Terms 2.3 names "Cuba, Iran, North Korea and Syria". If the list changes, the text should change or use a placeholder filled from the setting (like `{{success_fee_percent}}`). The Privacy Policy says "Sanctions screening at deal opening"; it now also runs at offer, bid, counter-offer, escrow start and referral payout. |
| OpenAPI | No new endpoints or fields. The existing `SANCTIONS_CHECK_FAILED` 403 is now also returned by offer, counter-offer, bid, escrow start and the admin payout. |

---

## 6. Other items counsel should see (short)

- **Subscription auto-renewal.** Pro buyer membership (monthly and annual) and team-seat add-ons auto-renew through Stripe; cancellation is through the Stripe customer portal (`stripebilling` `/billing_portal/sessions`). The FTC "click-to-cancel" rule was vacated by the 8th Circuit in July 2025, and the FTC reopened rulemaking with an ANPRM in March 2026. ROSCA still applies, and about 20 states (California's ARL above all, amended effective July 2025) require clear disclosure before purchase, affirmative consent, an annual-renewal reminder and online cancellation. Check the checkout copy, renewal reminders (we send none for annual plans) and the cancel path. Sources: [Gibson Dunn](https://gibsondunn.com/ftc-restarts-negative-option-rulemaking-after-eighth-circuit-vacatur-enforcement-under-rosca-continues/), [Jones Day](https://www.jonesday.com/en/insights/2026/05/ftc-revives-clicktocancel-rule-new-risks-for-subscription-businesses).
- **Reviews.** The FTC's rule on consumer reviews and testimonials (16 CFR Part 465, in force since October 2024) bans fake reviews and the suppression of negative ones. Our reviews are double-blind and limited to deal parties (`service/reviews.go`), and admins can **hide** a review. Counsel to approve the hiding criteria so hiding isn't "suppression". Success stories need both parties' consent (`service/sold.go`).
- **CAN-SPAM.** Marketing email has unsubscribe links and one-click `List-Unsubscribe` (`service/notify.go`, `emailtpl`). The weekly digest is double opt-in. A **physical postal address** must be in the footer of commercial email; check the footer template.
- **Valuation tool.** The public valuation estimate and paid valuation report (`internal/valuation`) are not appraisals. The disclaimer needs counsel's wording, and some states regulate "appraisal" only for real estate.
- **Accessibility.** ADA Title III suits against websites. CI runs Lighthouse for SEO only; consider a WCAG 2.1 AA audit before launch.
- **Data:** W-9s (section 4), proof-of-funds files (Postgres), identity results (Stripe holds them; we store only the session id), and signature records with IP addresses (`signature_records`). Check the privacy retention table against these.
- **Export controls on software assets.** Transferring source code with encryption to a foreign buyer can be an export (EAR, often License Exception ENC). Counsel to say whether sellers need a warning or an attestation in the asset-purchase agreement.
- **E-sign consent and agreement templates** are tracked under L-3. They are mentioned here only because a share-sale guardrail (section 1) would add an attestation to them.

---

## 7. Decisions for counsel and the owner

**Counsel**
1. [ ] The states where a success-fee business-sale venue needs a real-estate or business-broker licence, and whether a "venue" without negotiation is exempt in each.
2. [ ] Whether the **managed sale** must go through a licensed partner, be withheld in some states, or stop.
3. [ ] Share sales: allow, allow with the §15(b)(13) guardrails (control, active management, thresholds, no financing), or disable at launch. Whether a seller note counts as "arranging financing". State M&A-broker exemptions.
4. [ ] Whether a seller note is a security in our flow.
5. [ ] Sign-off on the money-transmission invariants (section 2).
6. [ ] The residence denylist: keep or remove **SY**; add **RU**, **BY** or others; and the Terms 2.3 wording to match.
7. [ ] Whether SDN screening is required before launch or within N days of launch; vendor; review procedure; sanctions policy and record retention.
8. [ ] Region blocking (Crimea, DNR, LNR) and IP-based controls.
9. [ ] Referral rewards: 1099-NEC or 1099-MISC; the threshold to use (recommend collecting the form before any payout, setting `0`); the W-8 handling for non-US referrers; and whether to use a payout vendor.
10. [ ] Terms 1.3 and 1.4 "broker" wording (with L-1).
11. [ ] Auto-renewal disclosures and reminders; the review-hiding policy; the CAN-SPAM postal address; the valuation disclaimer; export-control warning for code transfers.

**Owner**
1. [ ] Ask **Escrow.com** in writing: does it OFAC-screen buyer, seller and broker, may we rely on it, and does it issue 1099-Ks?
2. [ ] Choose a sanctions-screening vendor (S2) and a payout or tax-form vendor (section 4), or approve the in-house versions.
3. [ ] Approve the engineering backlog with estimates: share-sale toggle (0.5 d), share guardrails (2–3 d), state field and managed-sale gate (1–2 d), SDN screening (5–8 d), regions (1–2 d), IP signal (1–2 d), user-editable country (1 d), settings UI (0.5 d), W-8 path (1 d), tax-form encryption (1 d), 1099 export (1 d).
4. [ ] Apply counsel's denylist with an SQL update to `platform_settings.sanctioned_residence_countries`, and the tax-form threshold to `referral_w9_threshold_cents`.
