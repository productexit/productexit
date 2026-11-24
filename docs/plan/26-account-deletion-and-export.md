# 26 · Account deletion and data export

**Priority:** P3 · **Size:** M · **Depends on:** —

## Goal

Meet GDPR and CCPA rights of access and erasure without breaking deal records that must be kept for legal and financial reasons.

## Current state

- Most foreign keys to `users` are `ON DELETE RESTRICT` (offers, deals, messages), so deleting a user row isn't possible, and it shouldn't be.

## Stories

### 26.1 Export my data

*As a user, I want a copy of my data.*

**Acceptance criteria**
- `POST /me/export` queues a job. When it's ready (within 24 hours), the user gets an email link to `GET /me/export/{id}`, which requires auth and expires after 7 days.
- The export is a ZIP of JSON files: profile, settings, products and listings, offers, bids, deals (their own side), conversations they took part in, NDA signatures, notifications, reviews written and received, and billing entitlements. Uploaded files they own are included too.
- Other users' email addresses are never included.
- At most one export per 24 hours.

### 26.2 Delete my account

*As a user, I want to delete my account.*

**Acceptance criteria**
- Settings → "Delete account" requires the password (plus two-factor if enabled) and typing "DELETE".
- Refused with an explanation while the user has:
  - a published or `under_offer` listing (they must withdraw it first)
  - a deal not in `completed`, `cancelled` or `refunded`
  - a pending offer or a leading bid
- Deletion **anonymises** rather than removing the row:
  - email becomes `deleted+<id>@productexit.invalid` and the password hash is cleared
  - display name becomes "Deleted user"; avatar, bio, links, buyer profile, saved searches and watchlist are removed
  - refresh tokens are revoked, `deleted_at` is set and login is blocked
- Kept for 7 years, for legal and financial reasons: deals, signed agreements, NDA signatures, escrow mirror rows and audit log. Their personal fields are minimised where the law allows. The privacy policy (epic 08) documents what is kept.
- Draft products and listings are deleted. Messages stay visible to the other party with the sender shown as "Deleted user".
- A 14-day grace period: deletion is scheduled and cancelled if the user logs in. A worker runs it once the 14 days pass.

## Out of scope

- Erasure requests from people without an account, which are handled by support by hand.
