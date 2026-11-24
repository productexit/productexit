# 23 · Paid add-ons

**Priority:** P2 · **Size:** M · **Depends on:** 20, 16

## Goal

Higher-margin services sold one at a time to sellers and buyers.

## Stories

### 23.1 Valuation report (seller)

*As a seller, I want a detailed valuation report I can rely on.*

**Acceptance criteria**
- Product `valuation_report`. After purchase, a report is generated from the product's metrics (verified first) using the valuation model (epic 16). It includes:
  - comparable sold listings (epic 29)
  - a sensitivity table (multiple vs. growth and churn)
  - recommendations
- Rendered as an HTML page in Studio with print-friendly CSS (PDF generation isn't built yet). It's stored as a frozen snapshot (`valuation_reports`) so it doesn't change later.
- Included free with the `plus` and `premium` listing plans (epic 21). Plans are shipped but don't mention the report yet: check `listings.plan` (effective plan, `repos.GetListingPlan`) and add it to the plan step's benefits (`features/promotions/plan-step.tsx`).

### 23.2 Assisted due diligence (buyer)

*As a buyer, I want an expert to review a deal I'm in.*

**Acceptance criteria**
- Product `dd_review`, purchasable only while the buyer is in a `due_diligence` deal (epic 12).
- Creates a `service_requests (id, kind, user_id, deal_id, status requested|in_progress|delivered|cancelled, assignee_id, notes, deliverable_file_id)` row. Admins assign it to staff or a vetted partner.
- The assignee gets read-only access to the deal's data room (epic 13) for that deal only. Every access is logged and the seller sees it ("Product Exit reviewer viewed …"). **The seller must consent** before access is granted.
- The deliverable is uploaded to the buyer, and both get notifications.

### 23.3 Broker-managed sale (seller)

**Acceptance criteria**
- A "Talk to us about a managed sale" form for listings above $250k creates a lead in `/admin/leads`. There's no checkout: the success fee is negotiated and set as a per-listing `fee_bps` override by an admin.
- Admins can add a "Managed by Product Exit" broker (staff user) to a listing. The broker can read the seller's Studio and inquiries for that listing (audited).

## Out of scope

- A marketplace of third-party service providers.
