# Launch readiness review

**Date:** 2026-11-30 · **Scope:** the whole repo at `main` (`cb247f5`) plus the uncommitted working tree (epics 30 and 31).

## Verdict

**Not ready to launch.** The feature set is broad: it already goes past what most competitors offer at launch. What blocks launch is a short list of problems:

1. **The legal copy is not counsel-approved.** The Terms, Privacy and Acceptable Use pages in force are still placeholders; full drafts are waiting for review (L-1). Deal agreement templates are unreviewed drafts with unfilled placeholders (L-3).
2. **The production deployment is not running.** The Cloudflare setup is written and tested locally (`docs/DEPLOYMENT.md`), but nothing is provisioned or deployed. There are no backups, monitoring isn't set up, and partner accounts aren't in production (O-5, O-6, O-8).
3. **The work is uncommitted** (Q-2).

Each item below has an ID, a severity, where it is, and a suggested fix.

### Severity key

| Tag | Meaning |
|-----|---------|
| **P0** | Launch blocker: unsafe, broken, or a legal exposure. |
| **P1** | Fix before or within the first weeks after launch. Users will hit it. |
| **P2** | Important improvement. Schedule soon after launch. |
| **P3** | Nice to have, or hardening. |

### How this review was done

- Automated: `go build`, `go vet`, `go test -short ./...`, the **full integration suite against a fresh scratch database** (all 54 migrations applied; the database was dropped afterwards), `golangci-lint`, `govulncheck`, `npm run typecheck`, `npm run lint`, `vitest`, `npm audit --omit=dev`, and a production build size check.
- Manual: every route in `server.go` and `app.tsx`, the config and deploy files, nginx, auth and refresh, webhooks, uploads, rate limiting, email, legal content, agreement generation, the readiness checklist, Studio and deal-room UI, server-to-web enum drift, and a sweep for TODO, "Soon" and placeholder markers.
- Live probes (GETs only) against the running dev stack.
- **Not covered:** a click-through of every screen, mobile and accessibility testing with real devices or screen readers, load testing, and an end-to-end deal against the Escrow.com and Stripe sandboxes. Those are in the [pre-launch QA plan](#pre-launch-qa-plan) at the end.

---

## 1. Launch blockers (P0)

### Legal and compliance

| ID | Issue | Where | Fix |
|----|-------|-------|-----|
| **L-1** | **The Terms, Privacy and Acceptable Use drafts need counsel review.** The versions in force are still placeholders. Full drafts, with `[BRACKETED]` points for counsel, are loaded unpublished. Publishing does not check for unfilled brackets, and a published version can't be changed. The `ref` referral cookie also contradicts the cookie notice and Cookie Policy, which mention only the sign-in cookie. | `/admin/legal`, `server/migrations/056_legal_drafts_and_fees.sql` | Have counsel complete each draft (including the review note at the top), decide on consent for the `ref` cookie, then publish through `/admin/legal`. Don't edit the migration once applied. |
| **L-3** | **Deal agreements, the built-in NDA, the LOI and the e-signature wording need counsel review.** The asset purchase, share purchase, IP assignment and transition services templates still hold `[BRACKETED]` placeholders. **In production these can't be signed** (`DOCUMENT_HAS_PLACEHOLDERS`), so an accepted offer opens a deal that stalls at signatures, and new wording does not reach unsigned agreements already written. The built-in NDA has no governing-law or jurisdiction clause (and can be signed as is), custom NDA PDFs aren't checked for blanks, and the electronic-records consent is a one-sentence draft with no ESIGN disclosures (paper copy, withdrawal, system requirements). | `service/agreement_text.go`, `service/nda_text.go`, `service/loi_text.go`, `service/signing.go` | Have counsel approve the templates and consent, and supply wording for each placeholder (or add a step where the parties fill them in), plus a way to rewrite unsigned agreements on existing deals. |
| **L-6** | **Finish the sub-processor list, DPA and retention schedule.** The Privacy draft (L-1) names the sub-processors and has a retention table, but the database host, SMTP provider, several retention periods and the GDPR/CCPA DPA are placeholders. It also doesn't cover Sentry (if enabled), the signature audit records (IP, browser), or the executed PDFs kept in blob storage. | Privacy draft | Complete them during the L-1 review. |

> **L-5 (done, counsel still open):** Signup requires country of residence and an 18+ eligibility attestation (`058_eligibility_country.sql`). `openDeal` refuses CU/IR/KP/SY or a missing country with `403 SANCTIONS_CHECK_FAILED`. This is not an OFAC API; broker licensing, money-transmission, and a fuller sanctions review still need a counsel memo.

### Operations and deployment

| ID | Issue | Where | Fix |
|----|-------|-------|-----|
| **O-3** | **Per-IP limits must be verified behind the real proxy.** On Cloudflare the Worker passes the visitor's address, trusted only with `PROXY_SHARED_SECRET`. This is tested locally only. The compose/nginx path still depends on correct `TRUSTED_PROXIES`. | `ratelimit/clientip.go`, `deploy/cloudflare` | Check the recorded addresses in staging. Consider raising `signup_ip` for offices and carrier-grade NAT. |
| **O-5** | **There are no backups and no tested restore.** There is no point-in-time recovery and no restore runbook. Uploads, data-room files and the database must be backed up together. R2 has no object versioning. | — | Use managed Postgres with PITR, schedule copies of both R2 buckets, and run a restore drill before launch. |
| **O-6** | **Monitoring is built but not set up.** Sentry reporting (API and SPA), `/metrics` and alert rules exist, but there is no Sentry project, Prometheus, alert routing or uptime check, and nothing has been tried against real services. | `docs/MONITORING.md`, `deploy/monitoring/` | Create the Sentry projects and set `SENTRY_DSN`, `VITE_SENTRY_DSN` (rebuild the web app) and `METRICS_TOKEN`; run Prometheus and Alertmanager with the rules and fire a test alert; add outside uptime checks on `/health/ready` and `/`; choose log retention. |
| **O-8** | **Partner accounts aren't in production.** Escrow.com broker approval and production API keys, Stripe live mode (Identity, Billing with the catalog synced, Connect `read_only` with a live client ID and webhook endpoints subscribed to every event listed in AGENTS.md), Checkr production account and package, the GitHub App in production, SMTP provider with SPF, DKIM and DMARC, Plausible domain, and S3 bucket. | Admin → Integrations | Work through the [launch checklist](#launch-configuration-checklist). |

> **O-2 (done):** Avatars, logos, gallery images and OG cards use `storage.Images` (same `STORAGE_DRIVER` / `S3_*` as the data room; prefixes `avatars/`, `logos/`, `product-images/`, `og/`). Cloudflare no longer mounts s3fs for uploads. Still test uploads and restarts in staging; switching drivers does not copy objects.

### Quality gate

| ID | Issue | Fix |
|----|-------|-----|
| **Q-2** | **About 189 files are uncommitted on `main`,** including epics 30 (multi-currency) and 31 (digest, matchmaking, public API) and the newer migrations. CI has not run on GitHub against this tree. | Commit on a branch, review, and let CI pass before merging and freezing for launch. Once a migration reaches production it can't change. |

---

## 2. Bugs (P1 to P3)

| ID | Sev | Issue | Where | Fix |
|----|-----|-------|-------|-----|
| B-9 | P2 | **Revenue imports use a fixed placeholder FX table.** `fx_rates_usd`, seeded in migration 034 (EUR 1.08 and so on), is used instead of the ECB rates the FX service now refreshes every 6 hours, and the conversion is `float64`, which goes against the "never floats" money rule. | `service/revenue.go:466-490` | Use `fx_rates` (month-end rates for historical months) through `internal/fx` with `big.Rat`. |
| B-10 | P2 | **Price sorts compare raw cents across currencies,** so a ¥ listing sorts as far more expensive than a $ one. This is documented in AGENTS.md but is visible to buyers. | `repos/listings.go` | Sort on a USD-normalised expression from `fx_rates`. |
| B-11 | P2 | **The metric summary goes stale when costs change.** `product_metric_summary` is not refreshed when the account inventory changes, so margin and profit filters and sorts show old values. | `repos.RefreshMetricSummary` callers | Refresh after inventory saves. |
| B-15 | P3 | **JSON decode errors echo Go internals** ("Invalid JSON: json: unknown field …"). | `httpserver/json.go:28` | Map the error to a stable message, and log the detail. |
| B-16 | P3 | **`robots.txt` doesn't disallow** `/profile`, `/watchlist`, `/billing`, `/github`, `/verify-email`, `/reset-password` and `/newsletter/confirm`. | `service/seo.go` robots | Add them. These pages also send `noindex`. |
| B-17 | P3 | **The default `<meta name="description">` is "Goodbye software. Hello software."** It shows on every page that isn't SEO-rendered. There is no apple-touch-icon, web manifest or default OG image. | `clients/web/index.html` | Write real copy and add the icons and manifest. |
| B-18 | P3 | **Tests leave data in the dev database:** a "Test Product" listing is visible in the dev marketplace, and seeded auction `20000105` is mutated by the `CloseDue` tests. | Integration tests | Run integration tests against a throwaway database (as this review did), and change `make test-server` to create one. |
| B-19 | P3 | **Emails send long lines as 8-bit.** Bodies go out as `8bit` with no line wrapping, which breaks RFC 5322's 998-character limit for long paragraphs, and no `Message-ID` is set. Both hurt deliverability. | `internal/mailer/mailer.go:150-170` | Use quoted-printable and add `Message-ID: <uuid@domain>`. |
| B-22 | P2 | **Non-USD deals show `$` amounts** in the deal-structure panel and the promissory note. | `features/deal-structure/panel.tsx`, promissory note text | Format with the deal currency. |
| B-23 | P2 | **Seller-note deals show the wrong payment terms.** The escrow card shows the full price before funding instead of the upfront amount, and the LOI always says cash at close. | `pages/deal-page.tsx` `EscrowCard`, LOI panel | Use `upfrontCents`, and describe the seller note in the LOI. |
| B-24 | P2 | **Sellers can't see whether an offer is an asset or share sale** before accepting it, because the offer response has no `saleType`. | `models` offer, `openapi.yaml` | Add `saleType` to offers and show it. |

---

## 3. Missing features

### Needed for launch or right after (P1)

| ID | Feature | Notes |
|----|---------|-------|
| F-3 | **Support inbox and fuller help centre** | Public `/help` (FAQ + `support@productexit.com`) exists. Still needed: a staffed support inbox/rota, and deeper help content for disputes and deal-room questions. |
| F-5 | **Launch-day content and supply** | Real listings, or a waitlist mode. An empty marketplace kills conversion. Consider a "coming soon / join waitlist" toggle in `platform_settings`, and pre-seeding vetted sellers. |
| F-6 | **Admin KPI dashboard** | There is no single view of signups, listings by status, GMV, deals by stage, escrow volume, revenue (billing plus success fees), outbox failures or queue sizes. `/admin/billing` covers only billing. |
| F-9 | **HTML email templates** | Emails are plain text only. For a marketplace that handles money, branded HTML (with a text alternative) improves trust and deliverability. |
| F-11 | **Bidder commitment** | The winning bidder can walk away with no penalty. Consider a refundable bid deposit (Stripe hold) or a requirement for a verified identity or proof of funds above a threshold. |

> **F-4 (done):** Cloudflare Turnstile on signup, login, valuation and newsletter. Keys are `TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET_KEY` (Admin → Integrations). Production returns 503 until the secret is set; the site key is public on `GET /settings`. CSP allows `challenges.cloudflare.com`.
>
> **F-7 (done):** Admins can search `audit_log` at `/admin/audit` (`GET /api/v1/admin/audit`, admin-only). Filters: actor, action, entity, entity id, from/to; cursor pages of 50. Migration `063_audit_log_indexes.sql`. User and listing admin pages deep-link into it.
>
> **F-10 (done):** Bids/offers from accounts sharing the seller’s signup IP, device, or company email domain are allowed and flagged (`possible_shill` on `listing_flags`, audit `bid.possible_shill` / `offer.possible_shill`; migration `062_shill_flags.sql`). Same-account self-bid/offer still 403. False positives (office IP) are for staff review, not hard blocks.
>
> **F-8 (done):** Resend webhook `POST /api/v1/webhooks/resend` (`RESEND_WEBHOOK_SECRET`) suppresses hard bounces and complaints (`users.email_suppressed_at` + reason; migration `060_email_suppression.sql`). Outbox/marketing mail skips suppressed addresses; password reset, verify-email, and suspension notices still send. Admins can clear suppression on the user page.
>
> **F-1 (done):** On escrow release, `products.owner_id` moves to the buyer and `former_owner_id` keeps the seller (`061_product_ownership_transfer.sql`). Seller read-only archive at `/studio/archive`. Deal data rooms still key off `deals.seller_id`. Revenue tokens are not handed to the buyer (F-19). Already-sold products are not backfilled.

### Known unbuilt (from AGENTS.md and the docs) to decide on before launch (P2 and P3)

| ID | Feature | Status |
|----|---------|--------|
| F-12 | Plausible / Google Analytics traffic verification | Hidden from Studio connected sources. Build it, or leave hidden. |
| F-13 | Pushing handover progress to Escrow.com | Needs Escrow.com partner approval and the `As-Customer` header. Parties click through on Escrow.com today. Document this clearly in the deal room. |
| F-14 | CSP enforcement | Report-only today. Switch after two clean weeks, which starts at launch. The video smoke path is still pending (epic 27). |
| F-15 | Admin UI for category pages | `PUT /admin/categories/{slug}` exists with no UI. |
| F-16 | `price_drop` and `new_metrics` watch events | Defined, but nothing raises them. No path lowers a live price, so sellers can't reduce their asking price on a live listing. Consider allowing price **decreases**. |
| F-17 | Team seats for buyer membership | Not built. |
| F-18 | Reviews: pagination past 50, SEO `aggregateRating`, dev-seed reviews | Not built. |
| F-19 | Revenue connector handed to the buyer after close | Ownership transfer (F-1) is done; the seller’s sealed token still stays with them until they disconnect. |
| F-20 | Stripe Tax / VAT | `billing_automatic_tax` is off. Turn it on once Stripe Tax is registered for the jurisdictions where you sell. |
| F-21 | Broker-fee invoices and seller-note fee billing | Both flags are off by default. Decide with finance before launch. |
| F-22 | Message reports | Covered by epic 06. Confirm the queue is staffed. |
| F-23 | Accurate MRR history | MRR is rebuilt from current subscriptions (Stripe has no history); Paddle discounts aren't subtracted; Lemon Squeezy uses current variant prices. Show these caveats clearly on listing financials. |
| F-24 | Full-text search | Search is `ILIKE` over name, tagline, category and stack: no description, ranking or typo tolerance. Fine at launch volume; move to `tsvector` (or pg_trgm) later. |
| F-25 | Breached-password check | Passwords need 12 characters but aren't checked against known breaches (HIBP k-anonymity). |
| F-26 | Image metadata stripping | Avatars, logos and gallery images are stored as uploaded, including EXIF and GPS. Re-encode or strip metadata on upload. |
| F-27 | Login lockout abuse | Ten failed logins lock an email for 15 minutes, so anyone can lock out a known user. Consider lockout per (email, IP), or rely on Turnstile (done as F-4) in place of a hard lock. |
| F-28 | Domain verification required for every listing | `verify_domain` is required for all products. Apps without their own domain (browser extensions, mobile apps, API-only products) can't list. Make it optional with a clear "unverified domain" badge, or allow other proofs such as store listings. |

---

## 4. Improvements

### Performance

| ID | Sev | Item |
|----|-----|------|
| P-3 | P2 | **The pgx pool uses defaults** (`max(4, NumCPU)` connections) with about 20 background pollers plus request traffic. Set `pool_max_conns`, a `statement_timeout`, and `idle_in_transaction_session_timeout`. |
| P-4 | P2 | **Background pollers multiply with instances.** Each instance runs about 20 loops, some every 15–60 s. That's fine at one or two instances. Later, move to a single leader (advisory lock) or a job queue (`internal/jobs` was planned). |
| P-5 | P3 | **One SMTP connection per email.** The Monday digest will open thousands. Reuse connections or move to the provider's HTTP API. |
| P-6 | P3 | Add a Lighthouse **performance** budget to CI. Only SEO is checked today. |

### Security hardening

| ID | Sev | Item |
|----|-----|------|
| H-1 | P2 | **`JWT_SECRET` is reused as the key for share tokens, unsubscribe tokens, analytics salt, OAuth `state`, GitHub `state` and, without `SETTINGS_ENCRYPTION_KEY`, credential encryption.** Rotating it after a leak breaks every unsubscribe link and every saved credential. Derive a separate key per purpose with HKDF, and require `SETTINGS_ENCRYPTION_KEY` in production. |
| H-2 | P2 | **Escrow.com webhooks are unsigned.** The path token is the only check. It is mitigated by re-fetching. Access logs and nginx no longer record the raw token; rotate the token periodically. |
| H-3 | P2 | Rate-limit `/auth/password-reset/confirm`, `/auth/verify-email` and `/auth/logout` (no rule today). Tokens are 32 random bytes, so this is defence in depth. |
| H-4 | P2 | Add a Dependabot `docker` ecosystem entry for the `golang`, `node`, `nginx` and `distroless` base images. |
| H-5 | P3 | SMTP STARTTLS is opportunistic. Add an `SMTP_REQUIRE_TLS` setting (default on in production) so mail is never sent in clear text. |
| H-6 | P3 | Add an external penetration test (auth, IDOR on deals and data rooms, webhooks, uploads, SSRF in `siteinfo`) before the first real-money deal. |

### Product and UX

| ID | Sev | Item |
|----|-----|------|
| U-2 | P2 | **Onboarding.** There is no first-run guidance for buyers (set up a buyer profile, saved search, verification) or sellers (what the checklist means, what fees apply). |
| U-3 | P2 | **Fee transparency at the point of action.** Show the success fee, the Escrow.com fee payer and the plan fee on the offer-accept screen and in escrow setup, not only on `/legal/fees`. |
| U-4 | P2 | **Explain the Escrow.com hand-off in the deal room** (F-13): what to do on Escrow.com, in what order, and what Product Exit mirrors. Buyers will expect a "Confirm received" button to move money. |
| U-5 | P2 | Run an accessibility pass with a screen reader and keyboard on the core flows (signup, listing, offer, deal room, Studio checklist). ESLint jsx-a11y is on, but runtime testing hasn't been done. |
| U-6 | P2 | Mobile QA of the Studio, deal room and data room. They are table- and sidebar-heavy layouts. |
| U-7 | P3 | The footer reads "SaaS acquisitions only" while the checklist allows other product types. Make the positioning consistent. |

### Testing

| ID | Sev | Item |
|----|-----|------|
| T-2 | P2 | **Make the integration tests run on a scratch database by default** (B-18). They passed against a fresh database here, but the shared dev database fails some. |
| T-3 | P2 | **Extend the enum contract test beyond deals.** `features/deals/contract-drift.test.ts` checks deal and deal-structure enums against the DB `CHECK` constraints and Go models. Cover the other domains too. |
| T-4 | P3 | Load-test the marketplace search, listing detail, and auction bidding in the final minutes (anti-sniping extension under contention). |

> **T-1 (done, stub optional):** Playwright projects split — `npm run test:e2e` stays CSP-only for CI; `npm run test:e2e:money` covers signup→publish, offer→counter→accept→sign→`awaiting_funding`, and auction bid placement (`clients/web/e2e/`). Escrow fund/handover/complete needs `E2E_ESCROW_STUB_URL` + API `ESCROW_API_*` pointing at `e2e/stubs/escrow-com.mjs`. Auction closer and real verify-email link are not automated. See `clients/web/e2e/README.md`.

---

## Launch configuration checklist

Settings and accounts that must be in place on production day. Each should be checked off in staging first.

**Cloudflare (steps in `docs/DEPLOYMENT.md`)**
- [ ] Workers Paid plan, zone and zone settings; replace the `example.com` and `<ACCOUNT_ID>` placeholders
- [ ] Staging and production each have their own database, R2 buckets, secrets and hostname
- [ ] First staging deploy, then production; work through "What is not verified"
- [ ] GitHub environments for the manual deploy workflow

**Environment (API)**
- [ ] `APP_ENV=production`, `COOKIE_SECURE=true`, `PUBLIC_WEB_ORIGIN=https://…`
- [ ] `JWT_SECRET` and `SETTINGS_ENCRYPTION_KEY`: unique, 48+ random bytes, in the secret manager
- [ ] `DATABASE_URL` with `sslmode=require` or `verify-full` to managed Postgres, over a direct or session connection; migrations run by the deploy step only (`RUN_MIGRATIONS=false` on the API)
- [ ] `PROXY_SHARED_SECRET` set (Cloudflare), or `TRUSTED_PROXIES` = load balancer and nginx CIDRs (compose) (O-3)
- [ ] `SMTP_*` and `EMAIL_FROM` set before the first admin signs up (admin promotion needs a confirmed address)
- [ ] If a deployment has been using the `JWT_SECRET` fallback, plan for the new `SETTINGS_ENCRYPTION_KEY`: saved credentials, connector keys and two-factor secrets can no longer be decrypted
- [ ] Review the admin list on any existing database
- [ ] Uploads durable: one R2 bucket per environment with `STORAGE_DRIVER=s3` (images + data room); leave Admin → Integrations file-storage empty unless overriding (O-2 done)
- [ ] `SEED_DEMO_DATA` and `SKIP_EMAIL_VERIFICATION` unset; `BOOTSTRAP_ADMIN_EMAIL` set to the real owner (verify while signed in as that account)
- [ ] `WEB_SHELL_URL` reachable from the API (SEO render)

**Integrations (Admin → Integrations)**
- [ ] SMTP or provider credentials, `EMAIL_FROM` on a domain with SPF, DKIM and DMARC (`p=quarantine` or stricter); set `RESEND_WEBHOOK_SECRET` and point Resend at `/api/v1/webhooks/resend` (F-8 done)
- [ ] Escrow.com production broker account; `ESCROW_API_*` and `ESCROW_WEBHOOK_TOKEN`; webhook URL registered
- [ ] Stripe live: secret key, webhook endpoint `/api/v1/webhooks/stripe` subscribed to `identity.*`, `checkout.session.completed|async_payment_succeeded|expired`, `invoice.paid`, `customer.subscription.updated|deleted`, `charge.refunded`
- [ ] Stripe Connect: `STRIPE_CONNECT_CLIENT_ID`, redirect URI `<site>/api/v1/oauth/stripe/callback`, `/webhooks/stripe/connect` with `account.application.deauthorized`
- [ ] Billing catalog synced to Stripe (`synced: true`) for every plan, featured product, Pro membership and add-on
- [ ] Checkr production key, package and webhook secret (or hide background checks)
- [ ] GitHub App (production): callback `<site>/github/callback`, webhook `/api/v1/webhooks/github`, secret set
- [ ] `VITE_PLAUSIBLE_DOMAIN` set at build time and the domain added in Plausible
- [ ] Cloudflare Turnstile: `TURNSTILE_SITE_KEY` and `TURNSTILE_SECRET_KEY` (required in production; F-4 done)

**Platform settings to decide**
- [ ] `success_fee_bps`, `escrow_fee_payer`, `loi_threshold_cents`, `min_inspection_days`
- [ ] `publish_requires_kyc` (recommend **on** for launch, to keep quality up and fraud down)
- [ ] `listing_review_mode` (recommend `first_listing` or `all` for launch)
- [ ] `listing_plans` prices and fees, `early_access_hours`, `free_*_limit`
- [ ] `billing_automatic_tax`, `broker_fee_invoicing`, `seller_note_fee_billing`
- [ ] `rate_limits` overrides, especially `signup_ip`
- [ ] Legal: counsel versions published (L-1); the Fees page checked against the live prices and settings; `requires_reacceptance` set as appropriate

**Operations**
- [ ] Backups with PITR, and a restore drill done (O-5)
- [ ] Error tracking, metrics, uptime checks and alert routing (O-6)
- [ ] On-call and a support rota; a support inbox staffed for `support@productexit.com` (F-3)
- [ ] Admins and support staff have two-factor on (enforced for admins)
- [ ] Runbooks: escrow sync stuck, outbox backlog, a webhook secret rotation, suspending a fraudulent seller, a dispute referred to Escrow.com

---

## Pre-launch QA plan

A manual pass to run in staging with sandbox partners, covering what this review couldn't.

1. **Seller:** sign up, verify email, set up two-factor, create a listing (autofill, logo, gallery, video), connect Stripe test, Paddle and Lemon Squeezy sandboxes, verify the domain, link GitHub, sign handover terms, pick a plan and pay with a Stripe test card, publish, then check review mode, early access and the share link.
2. **Buyer:** browse, filter and search in two currencies, watch, save a search (instant alert), sign the NDA (built-in and custom PDF), get approved, open the data room (watermarked PDF, view-only), ask a question, message the seller with an attachment, make an offer, counter, accept.
3. **Deal:** both sign every agreement, start escrow on the Escrow.com sandbox, fund, handover (including the GitHub repo check), inspection, release, complete, both review, sale visibility, sold page, and a success story.
4. **Variants:** auction with reserve (met, not met, then counter the high bid), LOI deal over the threshold with walk-away, share sale, seller note with an earnout, a dispute through each outcome.
5. **Account:** password reset, email change, data export, deletion with the grace period then cancel, referral link, Pro membership with a failed payment and the grace period.
6. **Admin:** moderation queue, remove and restore, flags, disputes, message and review reports, suspend and reinstate, MFA reset, legal publish with re-acceptance, email template edit and test, API key issue and revoke.
7. **Cross-cutting:** two browser tabs at once, mobile Safari and Chrome, keyboard only, a screen reader on signup and the deal room, slow 3G first load (confirm code-split chunks + gzip), and the CSP report endpoint receiving no violations.

---

## Appendix: automated check results (2026-11-30)

The table below is the original review. After the fixes to the bootstrap admin, CI and production config validation, a local run the same day passed `go build`, `go vet`, the full Go tests on a fresh scratch database, `golangci-lint` 2.11.4 (0 issues), `govulncheck` (0 affecting the code), web typecheck and lint, and 299 web tests. CI now pins golangci-lint 2.11.4 (2.15.0 adds gosec findings to triage) and Lighthouse skips the `robots-txt` audit, which `vite preview` can't serve.

| Check | Result |
|-------|--------|
| `go build ./...`, `go vet ./...` | Pass |
| `go test -short ./...` | **1 failure:** `TestPublicAPINeedsAnAPIKey` (nil pool panic; S-2) |
| Integration tests (fresh scratch database, 54 migrations) | All pass except the same test |
| `golangci-lint run ./...` | **18 issues** (errcheck 7, errorlint 6, gosec 4, ineffassign 1) |
| `govulncheck ./...` | **19 standard-library vulnerabilities** reachable (fixed in Go 1.26.5 and 1.26.6); 7 more in dependencies that the code doesn't call |
| `npm run typecheck` | Pass |
| `npm run lint` | 0 errors, 1 warning |
| `vitest` | 35 files, 239 tests pass |
| `npm audit --omit=dev` | 0 vulnerabilities |
| Production bundle | Was one `index.js` 1,165,768 B (≈310 KB gzipped) with no code splitting; after P-1/P-2: entry ≈701 KB (200 KB gzip), first load ≈265 KB gzip with shared preloads; nginx gzip on |
| Live probes (dev) | `/health/ready` 200; `/api/v1/listings` 200 (shows a leftover "Test Product"); HEAD on GET routes now 200 (B-12 fixed) |
