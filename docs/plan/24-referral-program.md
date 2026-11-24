# 24 · Referral program

**Priority:** P2 · **Size:** M · **Depends on:** 20

## Goal

Users earn rewards for bringing in sellers whose listings close. Founders, indie-hacker communities and accountants become an acquisition channel.

## Stories

### 24.1 Referral links

*As a user, I want a personal link to share.*

**Acceptance criteria**
- Every user has a `referral_code` (8 characters, unique). The link `/r/<code>` sets a first-party cookie `ref` (90 days) and sends the visitor to the homepage or valuation page.
- At signup, a valid `ref` sets `users.referred_by`. A user can't refer themselves (same email domain, same IP within 24 hours, or a matching device signal all flag the referral for review).
- `/account/referrals` shows the link, signups, listings and closed deals referred, and rewards.

### 24.2 Rewards

**Acceptance criteria**
- When a referred seller's deal reaches `completed`, the referrer earns `platform_settings.referral_reward_bps` of Product Exit's success fee (default 20% of the fee), recorded in `referral_rewards (id, referrer_id, deal_id, amount_cents, currency, status pending|approved|paid|void, created_at)`.
- Rewards stay `pending` until the deal's inspection and refund window has passed. They're voided if the deal is refunded.
- Payouts are made manually at first: an admin marks them paid with a reference (PayPal or Wise). Payouts over $600 per year in the US need the referrer's W-9. Collect it through a form whose files are visible only to admins.
- Referred sellers get a discount: 1 free featured week (epic 21) granted as an entitlement on their first publish.

### 24.3 Abuse controls

**Acceptance criteria**
- Admins see flagged referrals and can void them.
- Rewards apply only to deals with KYC-verified sellers.

## Out of scope

- Automated payouts (Stripe Connect Express) as a follow-up.
- Tiered affiliate commissions.
