# 14 · Verified revenue: Stripe connector

**Priority:** P1 · **Size:** L · **Depends on:** —

## Goal

Sellers connect Stripe read-only. Sellbility computes MRR, revenue and customer counts from the source and shows a "Verified by Stripe" badge. Verified revenue is the strongest trust signal a SaaS marketplace can offer. Follow with Paddle and Lemon Squeezy.

## Current state

- `product_metrics.source` already allows `self_reported | stripe | paddle | lemon_squeezy`. A connector row for a month takes priority over the self-reported one.
- `product_sources` and `product_verifications` exist. The UI shows Stripe, Paddle and Plausible as "Soon".
- Stripe is already used for Identity (`STRIPE_SECRET_KEY`), but that is the **platform's** account, not the seller's.

## Stories

### 14.1 Connect Stripe (OAuth, read-only)

*As a seller, I want to connect my Stripe account with read-only access.*

**Acceptance criteria**
- Use **Stripe Connect OAuth with `scope=read_only`** (Standard). The platform client id goes in `integrations.Defs` as `STRIPE_CONNECT_CLIENT_ID`.
- `POST /studio/products/{id}/sources/stripe/connect` returns the authorize URL with a `state` (HMAC of the product id, user id and nonce, valid for 10 minutes).
- `GET /api/v1/oauth/stripe/callback`:
  - checks `state`
  - exchanges the code
  - stores the connected `stripe_user_id` and an encrypted access token (AES-GCM, as `integration_settings` does) in `product_sources`
  - redirects to the listing page
- One Stripe account can back only one product at a time, the same rule as for domains (`409 SOURCE_ALREADY_LINKED`).
- Disconnect revokes the token (`POST /oauth/deauthorize`) and keeps the historical metric rows, marked `source_disconnected_at`. The badge then reads "Verified until {date}".

### 14.2 Import and compute metrics

*As a seller, I want my metrics computed for me, so that I don't have to enter them.*

**Acceptance criteria**
- A background importer (`RevenueSyncService.Run`, started by `app.Run`, using `SKIP LOCKED` per source) pulls subscriptions, invoices, charges and refunds.
- It computes per month, for the past 24 months and the current one:
  - `mrr_cents`: the normalised sum of active subscription items at month end, monthly equivalent, excluding trials and 100%-off discounts, net of recurring discounts
  - `revenue_cents`: paid invoices plus one-off charges, minus refunds
  - `paying_customers`
  - the epic 15 metrics (churn, new and expansion MRR) in the same pass
- Multi-currency: convert to the listing currency using the rate at month end, from a single FX provider (see epic 30), and store the original currency too.
- The importer also responds to the `account.application.deauthorized` webhook.
- The first import runs within 5 minutes of connecting, then every day. The seller sees "Syncing…", then the last sync time.
- Pure computation functions with table-driven tests on fixture JSON (annual plans, prorations, coupons, cancelled at period end, trials, refunds).

### 14.3 Verified display and discrepancies

*As a buyer, I want to know which figures are verified.*

**Acceptance criteria**
- The listing page and cards show a "Verified by Stripe" badge with the last sync date. The MRR chart (`features/listing/mrr-chart.tsx`) marks verified months differently from self-reported ones.
- If the seller's self-reported current MRR differs from the connector figure by more than 10%, the public listing shows the connector figure and the seller sees a warning. It also feeds the moderation flags (epic 05.4).
- Add a marketplace filter "Verified revenue only".
- The readiness checklist (`service.Readiness`) gains an optional "Connect revenue source" item, worded as recommended rather than required.

### 14.4 Paddle and Lemon Squeezy

**Acceptance criteria**
- The same interface (`revenue.Connector`: `Authorize`, `Sync(ctx, since) ([]MonthMetrics, error)`) is implemented for Paddle (API key with read scopes, entered by the seller and encrypted) and Lemon Squeezy (API key).
- These connectors land after Stripe ships. The epic doesn't block on them.

### 14.5 Hand over the connector

**Acceptance criteria**
- When a deal reaches `completed`, the source stays connected only until the seller disconnects it, and the seller is prompted to. The buyer is never given the seller's token.

## Out of scope

- Writing to the seller's Stripe account.
- Moving the Stripe account to the buyer, which is a handover checklist item.
