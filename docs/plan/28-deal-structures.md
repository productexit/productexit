# 28 · Deal structures

**Priority:** P3 · **Size:** L · **Depends on:** 12

## Goal

Support the deal shapes used for SaaS acquisitions beyond "cash for assets at close": share (stock) sales, seller financing, earnouts and structured transition support.

## Current state

- Deals are asset sales only: agreements `asset_purchase`, `ip_assignment`, `transition_services` and `non_compete_support`. The full amount goes through one Escrow.com transaction.
- `support_days` is a single number.

## Stories

### 28.1 Sale type: asset vs. share

*As a seller with an incorporated company, I want to sell the entity itself.*

**Acceptance criteria**
- Listing field `sale_types_accepted` (`asset`, `share`, or both). LOI and offer field `sale_type`.
- A share sale uses a `share_purchase` agreement template instead of `asset_purchase` and `ip_assignment`, and adds handover items (share transfer instrument, register update, resignation of directors).
- The seller must disclose the entity's jurisdiction and confirm "no undisclosed liabilities". This goes into the data room's Legal folder (epic 13).
- The UI recommends legal counsel for share sales above $100k, and the LOI flow becomes mandatory for them.

### 28.2 Seller financing

*As a buyer, I want to pay part of the price over time.*

**Acceptance criteria**
- The offer or LOI can split the price into `upfront_cents` and a `seller_note` with principal, interest rate (APR, basis points), term in months and payment frequency.
- Only the upfront amount goes through Escrow.com at close. The note is documented in a `promissory_note` agreement signed by both parties.
- Product Exit tracks the repayment schedule (`deal_installments (id, deal_id, due_on, amount_cents, paid_at, confirmed_by_seller_at)`) with reminders. **Product Exit doesn't collect the instalments.** Both parties confirm each payment.
- The success fee is calculated on the full price, and the part on the note is billed to the seller through Stripe (epic 20) when the deal completes. This is configurable.

### 28.3 Earnouts

**Acceptance criteria**
- An LOI can include an earnout: a percentage of revenue, or a fixed amount if an MRR target is reached, over N months. The source is verified through the connector, which stays connected under the **buyer's** ownership after close.
- Product Exit shows progress against the target from the connector data and notifies both parties at each measurement date. Payment happens off-platform, and each payment is confirmed by both parties as with instalments.

### 28.4 Structured transition support

**Acceptance criteria**
- Replace the single `support_days` with a transition plan: hours per week, duration, channels (email, call) and included tasks.
- A post-close tracker logs support sessions. The buyer confirms each one, and both parties see hours used against hours agreed.

## Out of scope

- Collecting instalment or earnout payments (requires a money-transmission review).
- Equity rollover.
