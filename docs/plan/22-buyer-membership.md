# 22 · Buyer membership

**Priority:** P2 · **Size:** M · **Depends on:** 20, 09

## Goal

A paid buyer tier (similar to Acquire's) gives serious buyers early access and better tools. It brings recurring revenue and filters out casual buyers.

## Stories

### 22.1 Membership plans

**Acceptance criteria**
- A subscription product `buyer_pro` (monthly and annual). The entitlement is `subject_type = user`.
- Benefits, each enforced through `Entitlements.Has` in the service layer:
  1. **Early access:** new listings are visible to members for `platform_settings.early_access_hours` (default 48) before they appear in public search.
  2. Unlimited saved searches with instant alerts (free users: 3 saved searches, daily alerts only).
  3. Full metrics history and export (CSV of a listing's metrics, if the listing isn't NDA-masked for that user).
  4. A "Pro buyer" badge in the `BuyerCard`.
  5. Unlimited watchlist (free: 25).
- `/pricing` page compares Free and Pro.

### 22.2 Early access mechanics

**Acceptance criteria**
- Listings get `public_at = published_at + early_access_hours`. A seller can opt out per listing ("Show to everyone now").
- Before `public_at`:
  - `GET /listings` and facets include the listing only for members
  - `GET /listings/{id}` returns 404 to non-members, except deep links from the seller's own share. Those use a share token, so sellers can still send links.
- SEO (epic 07): the sitemap and indexable shell use `public_at`.
- Tests cover a member, a non-member, the seller and an admin.

### 22.3 Lifecycle

**Acceptance criteria**
- Cancel at period end through the customer portal. Benefits continue until `ends_at`.
- Failed payment: 7-day grace period, then the entitlement lapses. Saved searches beyond the free limit are paused, not deleted.

## Out of scope

- Team or fund seats (follow-up: multi-seat subscription).
