# 18 · Reviews and track record

**Priority:** P1 · **Size:** M · **Depends on:** —

## Goal

After a deal closes, buyer and seller review each other. Profiles show a verified track record (deals completed, total volume band, rating, responsiveness), so trust builds over time.

## Stories

### 18.1 Leave a review after a deal

*As a party to a completed deal, I want to review the other party.*

**Acceptance criteria**
- `deal_reviews (id, deal_id, reviewer_id, reviewee_id, rating 1–5, accuracy 1–5 (sellers only: was the listing accurate), communication 1–5, handover 1–5 (sellers only), body ≤ 2000, created_at, published_at, UNIQUE (deal_id, reviewer_id))`.
- Allowed only when the deal is `completed`, and for 60 days after.
- **Double-blind:** a review is published when both parties have submitted, or 14 days after the first submission, whichever comes first. Until then, neither side sees the other's review. This avoids retaliation.
- `deal_review_request` email when the deal completes, and a reminder after 7 days.
- Reviews can't be edited after publication. The reviewee may post one public reply (at most 1,000 characters).

### 18.2 Track record on profiles

*As a buyer or seller, I want to see someone's history on Sellbility.*

**Acceptance criteria**
- The public profile shows:
  - deals completed as buyer and as seller
  - deal volume band (e.g. "$100k–$500k total")
  - average rating with count
  - reviews
  - member since
  - average first response time to inquiries (median of first seller replies in `conversation_messages`, last 90 days)
  - identity, background-check and proof-of-funds badges
- If a listing's NDA hides its identity, the reviews and the deal list refer to it as "a SaaS business in {category}".
- The `BuyerCard` (epic 11) and the seller box on the listing page show the rating and deal count.

### 18.3 Moderating reviews

**Acceptance criteria**
- The reviewee can report a review. Reports go to the admin reports queue (epic 06) as a new type. Admins can hide a review with a reason, which is recorded in the audit log.
- Hidden reviews still count in "deals completed" but not in the rating.

## Out of scope

- Reviews of the platform itself.
- Reviews by buyers without a completed deal.
