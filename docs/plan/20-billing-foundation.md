# 20 · Platform billing foundation

**Priority:** P2 · **Size:** M · **Depends on:** —

## Goal

Sellbility can charge its own users (listing plans, featured placements, memberships, add-ons) through Stripe Billing. Every revenue epic (21–24) builds on this single shared foundation.

## Current state

- Platform revenue is only the success fee, charged as Escrow.com's `broker_fee` item.
- Stripe is already integrated for Identity (`STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `/webhooks/stripe`).

## Stories

### 20.1 Stripe customers and catalog

**Acceptance criteria**
- `billing_customers (user_id PK, stripe_customer_id, created_at)`, created on first purchase.
- `billing_products (key PK, kind one_time|subscription, stripe_price_id, amount_cents, currency, interval, active, metadata JSONB)`. Keys look like `listing_plan_pro` or `featured_7d`. Admins edit them in `/admin/billing/catalog`. Prices are synced to Stripe, never typed in only one place.
- Code refers to products by `key`, never by Stripe price id.

### 20.2 Checkout

*As a user, I want to pay with Stripe Checkout.*

**Acceptance criteria**
- `POST /billing/checkout {productKey, context: {productId?}}` creates a Checkout Session (mode `payment` or `subscription`) with `client_reference_id` and metadata, and returns the URL. The SPA redirects to it.
- Success and cancel URLs return to the right SPA page. Success shows "Processing…" until the webhook confirms. **Never grant anything on the redirect alone.**
- Stripe Tax is enabled (see epic 30), and invoices are emailed by Stripe.

### 20.3 Entitlements

**Acceptance criteria**
- `entitlements (id, user_id, product_key, subject_type listing|user, subject_id, starts_at, ends_at, source checkout|subscription|admin|referral, stripe_ref, revoked_at)`.
- The `/webhooks/stripe` handler (shared with Identity, dispatched by event type) handles `checkout.session.completed`, `invoice.paid`, `customer.subscription.updated|deleted` and `charge.refunded`. It is idempotent (`stripe_events_processed (event_id PK)`).
- `service.Entitlements.Has(ctx, userID, key, subject)` is the only check that features use.
- Admins can grant or revoke entitlements manually (audited).

### 20.4 Billing portal and history

**Acceptance criteria**
- `/account/billing` lists purchases, active subscriptions and entitlements. "Manage subscription" opens the Stripe Customer Portal session.
- Refunds are issued from Stripe. The `charge.refunded` webhook revokes the matching entitlement.

## Out of scope

- Changing how the success fee is collected (it stays on Escrow.com).
