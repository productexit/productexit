# 21 · Listing plans and featured listings

**Priority:** P2 · **Size:** M · **Depends on:** 20

## Goal

Sellers can pay for more exposure. Tiered listing plans and featured placements bring in revenue before any deal closes, and discourage low-effort listings.

## Stories

### 21.1 Listing plans

*As a seller, I want to choose a plan when I publish.*

**Acceptance criteria**
- Plans in `platform_settings.listing_plans`:
  - `basic`: free, the current behaviour
  - `plus`: one-time fee. Includes a "Plus" badge, inclusion in the weekly digest (epic 31), priority in default sort within its tier, and a valuation report (epic 23)
  - `premium`: higher fee. Includes everything in Plus, homepage placement for 7 days, a review call (manual, tracked as a task) and a reduced success fee (`fee_bps` override)
- The publish flow has a plan step. A paid plan goes through Checkout (epic 20), and the listing publishes **only after** the entitlement is granted (webhook). The readiness checklist is unchanged.
- The plan's success-fee override is copied into `deals.fee_bps` when a deal is created, so it's fixed per deal.
- Plans are not refundable after publish unless an admin removes the listing for a platform fault.

### 21.2 Featured placement

*As a seller, I want to boost a live listing.*

**Acceptance criteria**
- Products `featured_7d` and `featured_30d` give the entitlement `subject_type = listing`.
- While active:
  - the listing appears in a "Featured" strip at the top of the marketplace and of its category page, rotating fairly, at most 6 shown at once
  - the card shows a "Featured" label, which is required for transparency
- Featured listings are **not** placed above organic results in the main list. The strip is separate.
- Ends automatically. The seller gets `featured_ending` 2 days before.

### 21.3 Admin controls

**Acceptance criteria**
- Admins can grant free plans or features (promos) and see revenue by product in `/admin/billing`.
- A removed listing (epic 05) stops featuring immediately.

## Out of scope

- Ad auctions or bidding on placement.
