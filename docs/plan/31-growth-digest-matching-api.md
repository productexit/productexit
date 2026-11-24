# 31 · Growth: digest, matchmaking, public API

**Priority:** P3 · **Size:** L · **Depends on:** 09, 11

## Goal

Bring buyers back regularly and introduce matching buyers and sellers to each other proactively. Let trusted partners consume listings programmatically.

## Stories

### 31.1 Weekly newsletter digest

*As a subscriber, I want a weekly email of the best new listings.*

**Acceptance criteria**
- `/newsletter` signup for visitors too (double opt-in via a confirmation email), stored in `newsletter_subscribers (email, confirmed_at, unsubscribed_at, source)`. For users, `notify_digest` (default on for buyers).
- The Monday digest includes the week's new listings (Plus and Premium plans first, then by quality score: verified revenue, completeness, photos), newly sold listings with multiples (epic 29), and one guide.
- Plans are shipped (epic 21): rank with `effectivePlanSQL` / `planRankSQL` (`repos/promotions.go`), and add "In the weekly digest" to the plan step's benefits.
- It is sent in batches through the outbox at a controlled rate. Includes the one-click unsubscribe (epic 03.5).
- The NDA mask applies: masked listings appear by category and metrics only.

### 31.2 Buyer–seller matchmaking

*As a seller, I want to know which buyers are looking for something like mine.*

**Acceptance criteria**
- When a listing publishes, compute matching buyers from buyer profiles (epic 11: budget, categories, models, MRR range) and saved searches.
- The seller sees "N buyers match your listing" and can send an **invitation** ("You might be interested in…") to at most 20 matched buyers per listing. Buyers opt in to being invited (`buyer_profiles.open_to_invitations`, default on) and see only the listing, never the seller's contact details.
- Buyers can mark an invitation "not interested" with a reason. The seller sees the aggregated reasons.
- Rate limited (epic 04), and a buyer gets at most 5 invitations a week.

### 31.3 Read-only public API

*As a partner (newsletter, aggregator), I want to pull published listings.*

**Acceptance criteria**
- API keys issued by admins (`api_keys (id, name, owner, key_hash, scopes, rate_limit, created_at, revoked_at)`), passed as `Authorization: Bearer sk_…`.
- `GET /public-api/v1/listings` and `/listings/{id}` return the **masked summary** only, with the same visibility rules as anonymous browsing, including early access (epic 22). Documented in a separate OpenAPI file.
- Per-key rate limits (epic 04). Responses include a canonical link back to Product Exit.

## Out of scope

- Write access through the public API.
- Webhooks to partners.
