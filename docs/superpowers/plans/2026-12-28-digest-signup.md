# Digest signup implementation plan

**Goal:** make the weekly digest easy to join and measure.
**Spec:** `docs/superpowers/specs/2026-12-28-digest-signup-design.md`

- [x] **Form (web):** `features/newsletter/digest-form.tsx` exports `DigestForm({ source, eager? })` and `DigestPanel({ source, title, children })`. `/newsletter` uses `DigestForm eager`. Tests: sends the source, bot check waits for first use, focus moves to the result, hidden when signed in.
- [x] **Placement:** sources `homepage`, `marketplace`, `listing`, `guide`, `sold`.
- [x] **Valuation:** `POST /valuation/report` takes `subscribeDigest` (missing means false) and calls `NewsletterService.Subscribe(email, "valuation")` within the `newsletter_email` limit. Tests at the HTTP level: true sends a confirmation, missing doesn't.
- [x] **Guide slot:** `NewNewsletterService` leaves out guides tagged `help`.
- [x] **Counts:** `GET /api/v1/admin/newsletter` returns `nextIssueRecipients`, `lastIssue` and `sources[] {source, active, waiting, unsubscribed}`. The recipient query is shared with `QueueDigest`. Screens: `/admin/newsletter` and the iPhone admin app.
- [x] **Check:** Go, web and Swift tests, lint, type drift, and the pages in a browser.

**Review focus:** old apps that omit `subscribeDigest`; an address already subscribed; a failed bot check, then a retry; a database with no issues yet; a signup source the admin page has no label for.
