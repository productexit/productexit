# 17 · Seller listing analytics

**Priority:** P1 · **Size:** M · **Depends on:** 09

## Goal

Sellers see how their listing performs: views, watchers, NDA requests, inquiries and offers. They can then improve it, and they can see that the platform is sending them buyers.

## Current state

- No view tracking. `/studio` shows a listings table with some stats. The listing page has offers, NDA signatures and conversations, but no funnel.

## Stories

### 17.1 Record listing views

**Acceptance criteria**
- `listing_views (listing_id, day DATE, visitor_hash, source, PRIMARY KEY (listing_id, day, visitor_hash))`:
  - `visitor_hash` = SHA-256 of a daily-rotating salt + IP + user agent. Raw IPs are never stored.
  - `source`: a referrer class (`search`, `direct`, `social`, `email_alert`, `internal`, `other`)
- Recorded by `GET /listings/{id}` without slowing the response (insert after the response is sent, or batched). The seller's own views and staff views are excluded. Common bots are filtered by user agent.
- Daily totals roll up into `listing_view_daily (listing_id, day, views, unique_visitors, by_source JSONB)`, and raw rows older than 30 days are deleted.

### 17.2 Funnel dashboard

*As a seller, I want to see my listing's funnel.*

**Acceptance criteria**
- An "Analytics" tab on `/studio/listings/:productId`:
  - views and unique visitors over time (7 / 30 / 90 days)
  - watchers (epic 09)
  - NDA requests, approved, declined
  - conversations started
  - data room visitors (epic 13)
  - offers and bids, with the highest and median offer
- Traffic sources and the conversion rate at each step.
- `/studio` shows views and watchers (last 7 days) per row.
- Data comes from `GET /studio/products/{id}/analytics?range=`, and only for the owner (404 otherwise).

### 17.3 Benchmarks and tips

*As a seller, I want to know whether my numbers are good.*

**Acceptance criteria**
- Compare views and conversion with the median for listings in the same category and price band (shown only when there are 10 or more comparable listings).
- Rule-based tips: few photos, no video, no verified revenue, price above valuation range, slow replies to inquiries. Each links to the relevant editor.

### 17.4 Weekly seller report

**Acceptance criteria**
- `listing_weekly_report` email every Monday for published listings: views, watchers, new inquiries and offers, and one tip. Respects a new `notify_reports` preference.

## Out of scope

- Per-visitor identities. Sellers never see who viewed unless that person engaged (NDA, message, offer).
