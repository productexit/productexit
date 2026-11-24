# 12 · Letter of intent and exclusivity

**Priority:** P1 · **Size:** L · **Depends on:** 10

## Goal

For larger deals, the buyer and seller sign a non-binding **letter of intent (LOI)** first. It fixes price, structure, the due-diligence window and an exclusivity (no-shop) period. They move to the binding asset purchase agreement only after due diligence. This is how SaaS deals above roughly $50k close in practice.

## Current state

- Accepting an offer immediately creates a deal in `awaiting_signatures` with binding agreements (`asset_purchase`, `ip_assignment`, `transition_services`, `non_compete_support`).
- No due-diligence stage, and nothing stops other buyers while one buyer investigates.

## Stories

### 12.1 Choose an LOI flow

*As a seller, I want larger deals to go through an LOI, so that buyers can do due diligence before committing.*

**Acceptance criteria**
- `platform_settings.loi_threshold_cents` (default $50,000). An offer at or above it, or any offer where the seller enables "Use LOI" on the listing, follows the LOI flow.
- Accepting such an offer (or counter-offer) creates a deal in a new **first** status, `loi`, before `awaiting_signatures`. The status CHECK and every exhaustive `switch` on deal status in the web app must be updated. TypeScript's `never` check will flag the ones you miss.
- The listing becomes `under_offer`, as it does today.

### 12.2 LOI document

*As buyer and seller, we want a standard LOI to fill in and sign.*

**Acceptance criteria**
- The LOI fields:
  - price
  - payment structure (cash at close by default; seller financing and earnout after epic 28)
  - assets included (pre-filled from `listing_inclusions`)
  - due-diligence period (7–60 days, default 21)
  - exclusivity period (default the same as the due-diligence period, at most 60 days)
  - target close date
  - transition support days
  - conditions (free text, at most 2,000 characters)
  - governing law
- Either party can edit a draft. Each edit resets both signatures. Edits are logged in `deal_events` with a diff.
- Both parties sign with the existing `signature-field.tsx` component. The signed text is frozen into a new `deal_agreements` kind `loi` with the exact text and values as signed (as NDA signatures do).
- The LOI states clearly that it is **non-binding except** the exclusivity and confidentiality clauses.
- The LOI template lives in `service/loi_text.go`, versioned like `nda_text.go`.

### 12.3 Exclusivity

*As a buyer, I want exclusivity during due diligence, so that I don't lose the deal while I'm investing time.*

**Acceptance criteria**
- Once the LOI is signed, the deal moves to a new `due_diligence` status, and `exclusivity_ends_at` and `dd_ends_at` are set.
- While exclusivity is active:
  - the listing shows "Under LOI" and cannot accept new offers or NDA approvals for new buyers
  - existing other pending offers are paused, not declined. Their expiry is frozen, and those buyers are told "the seller is in exclusive talks"
- Either party can extend exclusivity by mutual agreement (both sign an amendment).

### 12.4 Exit from LOI

*As either party, I want to move forward or walk away cleanly.*

**Acceptance criteria**
- **Proceed:** the buyer clicks "Proceed to purchase agreement" and the seller confirms. The deal moves to `awaiting_signatures` with the LOI's terms carried into the asset purchase agreement. The existing flow continues from there.
- **Walk away:** either party can end the deal with a reason during `loi` or `due_diligence`. The deal is `cancelled`, the listing goes back to `published`, and paused offers resume.
- When exclusivity expires without proceeding, a worker reminds both parties at T−3 days and at T. After that the seller may relist without the buyer's consent.
- Every transition goes through `service/deals.go` under `FOR UPDATE` and is recorded in `deal_events`.

## Out of scope

- The data room (epic 13), although the `due_diligence` status is what unlocks it.
- Generating the LOI as a PDF. Agreement PDFs aren't built yet, so render the LOI as HTML and use print-to-PDF for now.
