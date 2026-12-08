# Launch checklist

**Date:** 2026-12-02 · **Scope:** the whole repo at `main` (`57956cb`) plus the uncommitted working tree (about 230 changed or new files: team seats, traffic verification, revenue handover, agreement fields, loop leadership, onboarding, a11y/mobile e2e, runbooks, load tests, backups).

This replaces `docs/launch-readiness.md` (2026-11-30). Item IDs are kept from that review so references in code, runbooks and `AGENTS.md` (L-3, L-4, O-5, O-6, H-6, T-4, F-19 …) still resolve. New items get new IDs.

## Verdict

**Not ready to launch.** The product goes past what most competitors ship at launch. Since the last review a lot was closed (see [What changed](#what-changed-since-2026-11-30)). What still blocks launch:

1. **Legal copy is not counsel-approved.** The Terms, Privacy, Acceptable Use and Cookie Policy in force are 177–511 character placeholders. Deal agreement templates still have **11 counsel blanks**, so in production **no purchase agreement can be signed** and every deal stalls at `awaiting_signatures` (L-1, L-3).
2. **Production is not deployed.** Hosting changed on 2026-12-07 from Cloudflare to **one DigitalOcean droplet** (`docs/DEPLOYMENT.md`). No droplet exists yet, there are no backups, monitoring is not wired, and the partner accounts are not live (O-1, O-5, O-6, O-8).

### Severity key

| Tag | Meaning |
|-----|---------|
| **P0** | Launch blocker: unsafe, broken, or a legal exposure. |
| **P1** | Fix before launch or in the first weeks after. Users will hit it. |
| **P2** | Important. Schedule soon after launch. |
| **P3** | Nice to have, or hardening. |

### How this review was done

- **Automated (2026-12-02):** `go build`, `go vet`, `go test -short ./...`, `golangci-lint` 2.11.4 (the CI pin), `govulncheck`, `npm run typecheck`, `npm run lint`, `vitest`, `npm audit --omit=dev`, and an OpenAPI type drift check (regenerated `openapi-types.ts` compared with the committed file). Results are in the [appendix](#appendix-automated-check-results-2026-12-02).
- **CI:** the last three `main` runs on GitHub Actions and the open Dependabot PRs.
- **Dev database:** legal document versions, `platform_settings` launch values and the billing catalog, read from the running dev stack.
- **Manual:** the previous review's open items re-checked one by one against the code; SPA routes compared with every internal link; a sweep for TODO, "Soon", "not built" and placeholder markers; the cookies and browser storage the app sets; the referral and shill signals; the password breach check; legal text compared with the features that now exist.
- **Not covered:** a click-through of every screen, real devices and screen readers, a load test against staging, and an end-to-end deal against the Escrow.com and Stripe sandboxes. Those are in the [pre-launch QA plan](#6-pre-launch-qa-plan).

---

## 1. Launch blockers (P0)

### Code and release

- [ ] **Q-5 · Tag a release candidate** and freeze features: fix bugs only from here until launch.

### Legal and compliance (needs counsel)

- [ ] **L-1 · Counsel finishes and publishes the Terms, Privacy and Acceptable Use Policy.** In the dev database the versions in force (v2) are placeholders: Terms 511 characters, Privacy 304, Acceptable Use 267. Full drafts (v3, effective 2026-12-30) contain `[BRACKETED]` points, and publishing doesn't check for unfilled brackets. A published version can't be edited. Publish from `/admin/legal`; never edit migration 056.
- [ ] **L-3 · Deal agreement templates: counsel wording for the 11 remaining counsel blanks.** Migration 072 made the party blanks fillable (names, addresses, company details, governing law, close date). The `[…: to be agreed by the parties]` blanks in `service/agreement_text.go` still need a lawyer: excluded assets and assumed liabilities, representations and warranties (two variants), IP warranties, IP the seller keeps, limitation of liability and indemnity (two), data protection, dispute resolution, governing law (counsel blank), and the transition-services fee and deadline. **With `APP_ENV=production` every asset purchase, share purchase, IP assignment and transition agreement is refused (`409 DOCUMENT_HAS_PLACEHOLDERS`)**, so no deal can reach funding. After the wording lands, run `POST /admin/deals/agreements/reissue`.
  - [ ] Built-in NDA (`service/nda_text.go`): add governing law and jurisdiction. Adding a counsel blank would block every built-in NDA in production, so counsel must supply the final wording, not a blank.
  - [ ] LOI text (`service/loi_text.go`): counsel review.
  - [ ] E-signature consent (`ESignConsentText`, `service/signing.go`): it is one sentence. Add the ESIGN disclosures (paper copy, how to withdraw, hardware and software requirements), then bump `ESignConsentVersion`.
- [ ] **L-6 · Finish the sub-processor list, DPA and retention schedule** in the Privacy draft. It names Stripe, Escrow.com, Checkr, GitHub, Paddle, Lemon Squeezy, Plausible and Cloudflare. It doesn't mention:
  - [ ] Sentry: **not used at launch** (O-6), so leave it out. Plausible is not used for the site's own analytics either: name it only as the provider sellers connect for traffic verification.
  - [ ] the database host and the email provider by name (Resend is referenced only as "email provider")
  - [ ] the Have I Been Pwned range lookup (`service/password_breach.go`): only a 5-character SHA-1 prefix is sent, but disclose it
  - [ ] signature audit records (IP, browser) and executed PDFs kept after account deletion (migrations 057 and 059)
  - [ ] team seats: members see the owner's name, and the owner sees members' emails (migration 070)
  - [ ] Plausible Stats API keys and imported traffic (migration 073), and revenue connector data held after a sale for earnouts (migration 071)
  - [ ] the GDPR/CCPA DPA and the remaining placeholder retention periods
- [ ] **L-7 · Cookie Policy and notice versus the `ref` cookie.** The Cookie Policy (v2) says "only essential cookies: a sign-in cookie". `GET /r/{code}` sets a 1st-party `ref` cookie (`httpserver/referrals.go`) for referral attribution. Either list it as a functional cookie, with a consent decision from counsel, or stop setting it (carry the code in `sessionStorage` through signup instead). The Cookie Policy has no counsel draft at all yet.
- [ ] **L-8 · Fees page doesn't cover team seats.** `buyer_pro_seat` add-ons (migration 070) are a paid product, but they're not in `legalPlaceholders` (`service/legal_fees.go`) or the fees text. AGENTS.md requires every paid product to be reflected there. Add a placeholder and a new fees version, or don't sell seats at launch. Note that there is **no `buyer_pro_seat` row in the catalog** yet.
- [ ] **L-5 · Counsel memo on regulatory position.** This is only partly done in code: the 18+ attestation, country of residence, and a block on CU/IR/KP/SY at `openDeal`. Still open: broker licensing, money transmission (Product Exit never holds funds, because Escrow.com does), a fuller sanctions process than a country list, and the 1099/W-9 position on referral rewards.
- [ ] **L-9 · Publish counsel versions with `requires_reacceptance` where needed.** Terms and Privacy need `effective_at` at least 14 days out. With the go-live reset (`DEPLOYMENT.md`) no accounts exist when you publish, so publish right after the reset, effective at once, without re-acceptance; the 14-day rule applies to later versions.

### Operations and deployment

- [ ] **O-1 · Provision and deploy production on DigitalOcean** (`docs/DEPLOYMENT.md`). **Production only, no staging:** one **1 GB / 1 vCPU** droplet (about USD 6/month, 2 GB swap). Until launch it is the test environment (test partner keys, Escrow.com sandbox set explicitly, waitlist on, `noindex`); every check below marked "before launch" runs there, then the **go-live reset** (`DEPLOYMENT.md`, "Before launch: test, then reset") wipes the database and uploads bucket before real users arrive. Images are built by `.github/workflows/images.yml` and pulled from GHCR (`docker-compose.droplet.yml`): the droplet is too small to build. Each droplet has a reserved IP, a Cloud Firewall (22, 80, 443 only), Caddy for TLS, Postgres in the compose stack, its own Spaces uploads bucket, its own `.env` and hostname. Work through every box under "What is not verified" in `DEPLOYMENT.md`, including a rollback and a reboot. The Cloudflare plan (`DEPLOYMENT-cloudflare.md`, `deploy/cloudflare/`) is parked; `deploy-cloudflare.yml` is not used.
- [ ] **O-3 · Check that per-IP limits see real client addresses** on the droplet before launch. `legal_acceptances.ip` for a test signup should be your address, including when you send a forged `X-Forwarded-For` (`TRUSTED_PROXIES=172.16.0.0/12` behind Caddy; steps in `DEPLOYMENT.md`, "Verifying client IPs"). Keep Cloudflare's proxy off the domain, or the API sees Cloudflare's addresses. Decide whether to raise `signup_ip` for offices and carrier-grade NAT.
- [ ] **O-5 · Backups and a restore drill.** `scripts/backup/backup.sh`, `restore-drill.sh` and `docs/runbooks/backup-restore.md` exist; they haven't been run against staging. On the droplet, Postgres runs in a container with no point-in-time recovery, so the backups are the recovery plan: install `scripts/backup/cron.sh` as a daily cron job (dump uploaded to a Spaces backup bucket in another region with its own key, uploads bucket mirrored), run it before every deploy, turn on DigitalOcean droplet backups as an extra, and alert when no dump appears in 26 hours. Recovery point is up to 24 hours; move to every 6 hours or managed Postgres once deals are funded. Run the drill on your laptop (there is no staging), never the production database, and record the recovery time and recovery point in the [launch log](#launch-log).
- [ ] **O-6 · Wire up monitoring** (`docs/MONITORING.md`). **Launch runs without Sentry, Prometheus or Plausible** (decided 2026-12-07: `SENTRY_DSN`, `METRICS_TOKEN`, `VITE_SENTRY_DSN` and `VITE_PLAUSIBLE_DOMAIN` stay unset). Instead: outside uptime checks on `/health/ready`, `/` and one listing page; DigitalOcean CPU, memory and **disk** alerts; a dead-man's-switch on the backup cron; a daily `ERROR` log check and a weekly look at Admin → Emails (`MONITORING.md`, "At launch"). Nothing alerts on errors or a hung background loop until server-side Sentry (free tier; recommended once real money moves) or Prometheus (after a resize to 2 GB) is added.
- [x] **O-7 · Use a direct or session-mode database connection.** Loop leadership (`internal/leader`) holds session advisory locks on one dedicated connection, so a transaction-mode pooler breaks it. On the droplet the API connects straight to the Postgres container over the compose network (no TLS needed, nothing leaves the host). If you later move to DigitalOcean Managed Postgres, use its direct port, not the PgBouncer pool, with `sslmode=verify-full`.
- [ ] **O-8 · Partner accounts in production.** Work through the [configuration checklist](#5-launch-configuration-checklist) below.

---

## 2. Bugs and inconsistencies

No open bugs. New ones found during QA get the next free number (B-27 onward).

> B-17's default OG image (`public/og-default.png`, 1200×630) is still **placeholder art**; replace it with real brand art before launch (see U-8).

---

## 3. Missing features and decisions

### Needed for launch or right after (P1)

- [ ] **F-3 · Support.** There is a public `/help` page (FAQ and `support@productexit.com`). Still needed: a monitored inbox and rota, a response-time target, and help articles on disputes, escrow steps and the deal room.
- [ ] **F-5 · Launch-day supply.** Waitlist mode is built (Admin → Waitlist; `waitlist_mode` is `false` in dev). Recruit and vet the first sellers and real listings before turning it off. Test listings made on the droplet before launch are removed by the go-live reset (`DEPLOYMENT.md`); recruit real sellers to list after it.
- [ ] **F-13 · Escrow.com steps happen on Escrow.com.** Product Exit doesn't push handover progress to Escrow.com, which needs partner approval and the `As-Customer` header. Make sure the deal room and the help page say clearly that both parties agree, pay, ship, receive and accept **on Escrow.com**.
- [ ] **F-29 · Sell team seats, or hide them.** Team seats are built (migration 070), but there is no `buyer_pro_seat` add-on in the catalog, so only the plan's `metadata.seats` applies. Decide the price, create and sync the catalog row, and update the fees page (L-8). Otherwise make sure `/account/team` doesn't advertise seats you can't buy.
- [ ] **F-30 · Escrow.com broker approval for real money.** Check the success fee (`success_fee_bps` = 500, 5%) and `escrow_fee_payer` (`buyer`) against the broker agreement Escrow.com signs.

### Decide before launch (P2 and P3)

| ID | Item | Status and decision |
|----|------|---------------------|
| F-14 | CSP enforcement | Report-only. Switch to enforcing after two clean weeks of `/api/v1/csp-report`; the clock starts at launch. The video smoke path from epic 27 is still pending. |
| F-18 | Reviews | `aggregateRating` on profiles is done. Pagination beyond 50 reviews and dev-seed reviews are not built. Fine at launch volume. |
| F-20 | Stripe Tax / VAT | `billing_automatic_tax` is off. Register Stripe Tax where you have nexus first. Finance must decide whether launch prices include tax. |
| F-21 | Broker-fee invoices and seller-note fee billing | Both are off (`broker_fee_invoicing`, `seller_note_fee_billing`). Decide with finance. |
| F-22 | Moderation staffing | Queues exist for listings, disputes, message reports, review reports, proof of funds and flags. Name who works them and how fast (SLA). |
| F-24 | Search quality | `ILIKE` over name, tagline, category and stack: no description, no ranking, no typo tolerance. Fine at launch; move to `tsvector` or `pg_trgm` later. |
| F-31 | Google Analytics traffic verification | Not built. Plausible is built (F-12). Leave GA out of Studio, as it is now. |
| F-32 | Built-in NDA governing law | See L-3. |

---

## 4. Improvements

### Security hardening

- [ ] **H-6 · External penetration test** on the droplet before the go-live reset (test keys only), and in any case before the first real-money deal. The scope is written (`docs/security/pentest-scope.md`); fill in the `<placeholders>`, book a tester, and fix or accept the findings.
- [ ] **H-2 · Escrow.com webhooks are unsigned.** The path token is the only check, mitigated because the body is only used to choose what to re-fetch. Rotate on a schedule (`runbooks/webhook-secret-rotation.md`), and confirm the token appears in no log: nginx skips that location, and Caddy's access log stays off.
- [ ] **H-7 · Admins and support use two-factor.** It is enforced for admin routes. Make support staff turn it on as well, and check the admin list on the production database.
- [ ] **H-8 · Rotate every secret that has been in a dev `.env`** before production. Production config refuses known shipped values, but not values pasted into a teammate's machine.

### Product and UX

- [ ] **U-2 · Onboarding QA.** The buyer and seller onboarding panel is built (`features/onboarding`). Walk through it as a new buyer and a new seller, and check that it reads right when there are fees, KYC and review mode.
- [ ] **U-5 · Accessibility.** `e2e/a11y.spec.ts` exists but isn't run in CI. Run `npm run test:e2e:a11y`, then do a manual keyboard and screen-reader pass (VoiceOver plus Safari, NVDA plus Firefox) over signup, a listing, an offer, the deal room and the Studio checklist.
- [ ] **U-6 · Mobile.** `e2e/mobile.spec.ts` exists. Also test real iOS Safari and Android Chrome on the Studio, deal room and data room, which use heavy tables and sidebars.
- [ ] **U-8 · Brand assets.** Replace the placeholder OG image and check the favicon, icons and manifest.
- [ ] **U-9 · Empty states at launch.** With little supply, the homepage, `/sold` (category medians are hidden under 5 sales), the featured strip, the digest (an empty week sends nothing) and the category pages will look empty. Write copy that turns the empty state into a waitlist or seller call to action, and fill the `category_pages` intros (`PUT /admin/categories/{slug}`).

### Testing

- [ ] **T-2 · Run the money-path e2e** (`npm run test:e2e:money`) against the droplet before the go-live reset with the Escrow.com stub, and once by hand against the real Escrow.com sandbox. CI runs only the CSP project.
- [ ] **T-4 · Load test.** The k6 scripts are in `loadtest/k6` (search, listing detail, auction bidding). Run them against the droplet before the go-live reset, tune the thresholds (they are starting points, not SLOs), and record the results in the [launch log](#launch-log). Include the last minute of an auction (anti-sniping extension under contention) and the capacity of the 1 GB droplet (watch memory and swap during the test; resize to 2 GB if it swaps under the expected launch load).
- [ ] **D-1 · Held dependency upgrades.** Dependabot #9, pdfcpu 0.11 → 0.16 (five minor versions): pdfcpu watermarks data-room PDFs and merges custom NDAs into executed copies, so run the `dataroom` and `executed` tests and open a stamped PDF by hand before merging. Dependabot #13, Go 1.26 → 1.27: also update `go.mod` and the CI `go-version-file`, then re-run `govulncheck`. Neither blocks launch.
- [ ] **T-5 · Full integration suite on a fresh scratch database** with all 73 migrations (`make test-server` against a new database, not the shared dev one), then drop it.

---

## 5. Launch configuration checklist

Check each item on the droplet before launch. Items stored in the database (Admin → Integrations, platform settings, the billing catalog, legal versions) are wiped by the go-live reset: enter test values first, then the live ones after the reset.

**DigitalOcean** (steps in `docs/DEPLOYMENT.md`)
- [ ] Droplet per environment (Ubuntu 24.04, Basic 1 GB / 1 vCPU / 25 GB, 2 GB swap), reserved IP, droplet backups on, monitoring agent on with a memory alert (resize to 2 GB when it fires).
- [ ] GitHub environment `production` (no variables needed); **Build images** run; the droplet has a read-only deploy key and a `read:packages` token for `ghcr.io`; `IMAGE_TAG` set in `.env`.
- [ ] Cloud Firewall: inbound 22, 80, 443 only. Ports 3000, 5432 and 8080 unreachable from outside (the overlay binds 3000 and 5432 to loopback; Docker bypasses `ufw`).
- [ ] DNS `A` records to the reserved IP, **not** proxied through Cloudflare. Caddy issues the certificate; `www` redirects.
- [ ] Spaces: a private uploads bucket with a bucket-scoped key for the API, and a backup bucket in another region with its own key.
- [ ] Docker log rotation in `/etc/docker/daemon.json`; Caddy access log off.
- [ ] Backup cron installed (`scripts/backup/cron.sh`) and the first dump seen in the backup bucket.
- [ ] Every box under "What is not verified" ticked on the droplet before the reset.

**Environment (API)**
- [ ] `APP_ENV=production`, `COOKIE_SECURE=true`, `PUBLIC_WEB_ORIGIN=https://…` (no path, no trailing slash).
- [ ] `JWT_SECRET` and `SETTINGS_ENCRYPTION_KEY`: unique, 48+ random bytes, in the secret manager. If any environment used the `JWT_SECRET` fallback, saved credentials, connector keys and TOTP secrets won't decrypt under the new key.
- [ ] `COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml:docker-compose.droplet.yml`, `IMAGE_TAG` and `POSTGRES_PASSWORD` (`openssl rand -hex 32`) in `/srv/productexit/.env` (mode 600). `DATABASE_URL` unset: the overlay points it at the Postgres container. Migrations run at API startup, so dump before each deploy.
- [ ] `TRUSTED_PROXIES=172.16.0.0/12` (Docker networks behind Caddy), checked before launch (O-3).
- [ ] `STORAGE_DRIVER=s3` and `S3_*` for the environment's Spaces bucket (`S3_ENDPOINT=https://<region>.digitaloceanspaces.com`).
- [ ] `SMTP_*` and `EMAIL_FROM` set **before** the first admin signs up (promotion needs a confirmed address). DigitalOcean often blocks outbound 25/465/587: use Resend's port **2587** (STARTTLS), not 2465.
- [ ] `SEED_DEMO_DATA` and `SKIP_EMAIL_VERIFICATION` unset. `BOOTSTRAP_ADMIN_EMAIL` is the real owner, who signs up, confirms, and then restarts the API.
- [ ] `WEB_SHELL_URL` reachable from the API (SEO renderer; the compose default `http://web:3000/index.html` is right).
- [ ] `SENTRY_DSN`, `METRICS_TOKEN`, `VITE_SENTRY_DSN` and `VITE_PLAUSIBLE_DOMAIN` left **unset** (no Sentry, metrics or site analytics at launch, O-6).

**Integrations (Admin → Integrations)**
- [ ] Email: provider credentials. `EMAIL_FROM` on a domain with SPF, DKIM and DMARC (`p=quarantine` or stricter). `RESEND_WEBHOOK_SECRET`, with Resend posting to `/api/v1/webhooks/resend`.
- [ ] Escrow.com: production broker account, `ESCROW_API_EMAIL`, `ESCROW_API_KEY`, `ESCROW_API_BASE` (production, not sandbox), `ESCROW_WEBHOOK_TOKEN`, webhook URL registered.
- [ ] Stripe live: `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`. The endpoint `/api/v1/webhooks/stripe` is subscribed to `identity.*`, `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.expired`, `invoice.paid`, `customer.subscription.updated`, `customer.subscription.deleted` and `charge.refunded`.
- [ ] Stripe Identity enabled on the live account.
- [ ] Stripe Connect: `STRIPE_CONNECT_CLIENT_ID` (live), redirect URI `<site>/api/v1/oauth/stripe/callback`, `/api/v1/webhooks/stripe/connect` with `account.application.deauthorized`, `STRIPE_CONNECT_WEBHOOK_SECRET`.
- [ ] Billing catalog synced to live Stripe (a price id on every row): `listing_plan_plus`, `listing_plan_premium`, `featured_7d`, `featured_30d`, `buyer_pro_monthly`, `buyer_pro_annual`, `valuation_report`, `dd_review`, plus `buyer_pro_seat` if selling seats (F-29). Prices match the fees page.
- [ ] Checkr: production key, package and webhook secret. Otherwise make sure background checks are hidden (starting one returns 503).
- [ ] GitHub App (production): callback `<site>/github/callback`, "request user authorization during installation" on, webhook `/api/v1/webhooks/github` with a secret.
- [ ] Plausible: not used for the site's own analytics at launch. The sellers' traffic connector (F-12) still calls Plausible's Stats API with each seller's own key; leave `PLAUSIBLE_API_BASE` unset (plausible.io).
- [ ] Cloudflare Turnstile: `TURNSTILE_SITE_KEY` and `TURNSTILE_SECRET_KEY`. Production returns 503 on signup and login without them.

**Platform settings to decide** (current dev values in brackets)
- [ ] `success_fee_bps` [500], `escrow_fee_payer` [`buyer`], `min_inspection_days` [7], `loi_threshold_cents` [5,000,000 = $50k]
- [ ] `publish_requires_kyc` [false]. **Recommend true** for launch.
- [ ] `listing_review_mode` [`off`]. **Recommend `all`** for launch, then `first_listing`.
- [ ] `identity_required_amount_cents` [1,000,000 = $10k] (Admin → Settings)
- [ ] `listing_plans` fees and homepage days, `early_access_hours` [48], `free_saved_search_limit`, `free_watchlist_limit`, `offer_max_rounds`, `offer_default_expiry_days`
- [ ] `supported_currencies` [USD, EUR, GBP, AUD, CAD]: confirm Escrow.com settles each one for your account.
- [ ] `billing_automatic_tax`, `broker_fee_invoicing`, `seller_note_fee_billing` [all false] (F-20, F-21)
- [ ] `rate_limits` overrides, especially `signup_ip`. `password_breach_check` [default true].
- [ ] `waitlist_mode` for the soft-launch period (F-5)
- [ ] `referral_hold_days`, `review_window_days`, `review_publish_after_days`, `billing_grace_days`, `digest_hour_utc`, `digest_batch_per_minute`
- [ ] Legal: counsel versions published (L-1, L-9). Read the fees page against live prices and settings.

**People and process**
- [ ] On-call rota and escalation path. Runbooks read by whoever is on call: `docs/runbooks/` (escrow sync stuck, outbox backlog, webhook secret rotation, suspending a fraudulent seller, dispute referred to Escrow.com, backup and restore).
- [ ] A support inbox staffed (F-3), and a moderation owner for each queue (F-22).
- [ ] An incident template and a status page, or at least a public channel for outages.

---

## 6. Pre-launch QA plan

A manual pass on the production droplet before the go-live reset, with sandbox partners. Tick each flow and note bugs as B-numbers above.

- [ ] **Seller:** sign up, verify email, turn on two-factor. Create a listing with autofill, logo, gallery and video. Try the no-domain path (browser extension). Verify a domain by DNS. Connect the Stripe test, Paddle sandbox and Lemon Squeezy sources. Connect Plausible with a site on the verified domain, and try a mismatched site. Link GitHub. Sign the handover terms. Pick a plan and pay with a Stripe test card. Publish. Check review mode, early access and the share link.
- [ ] **Buyer:** browse, filter and search in two currencies. Watch a listing. Save a search with an instant alert. Sign an NDA (built-in, then a custom PDF that has blanks the seller must confirm). Get approved. Open the data room (watermarked PDF, view-only download refused). Ask a question. Message the seller with an attachment. Make an offer, counter it, accept it.
- [ ] **Deal:** fill every party blank in the agreement fields. Both parties sign every agreement. Check that the executed PDFs arrive by email and in `/me/signed-documents`. Start escrow on the Escrow.com sandbox, fund it, hand over (including the GitHub repo check), inspect, release, complete. Ownership moves to the buyer. Both parties review. Set sale visibility. Check the sold page and a success story.
- [ ] **After the sale:** the seller's revenue connector is retired (or held while an earnout is due). Check the buyer's connect prompt, the buyer linking their own Stripe, and the seller's archive view. Do the same for traffic.
- [ ] **Variants:** an auction with reserve (met, not met, then counter the high bid); an LOI deal over the threshold with a walk-away; a share sale; a seller note with an earnout; a dispute through each outcome (`resume`, `cancel`, `refer_to_escrow`); `POST /admin/deals/agreements/reissue` after a template change.
- [ ] **Membership and teams:** Pro monthly. A failed payment, the grace period, then lapse. Invite a team member, accept, check that the seat covers early access, remove them, and confirm the free limits return.
- [ ] **Account:** password reset, a breached password refused, email change (also blocked once a deal is funded), data export, deletion with the grace period then cancel, a referral link with a referred signup.
- [ ] **Admin:** moderation queue, remove and restore, flags (including `possible_shill`), disputes, message and review reports, suspend and reinstate (listings removed and returned to draft), MFA reset, legal publish with re-acceptance, edit and test an email template, requeue failed emails, issue and revoke an API key, waitlist on and off, the audit log.
- [ ] **Cross-cutting:** two tabs at once (refresh-token grace). Mobile Safari and Chrome. Keyboard only. A screen reader on signup and the deal room. First load on slow 3G. No CSP reports during the whole pass. Emails render in Gmail, Outlook and Apple Mail, unsubscribe links work, and no email ever shows the other party's address.
- [ ] **Failure drills:** restart the container in the middle of an auction close; kill the database connection and watch loop leadership fail over; stop SMTP and watch the outbox hold rows, then drain; feed the Escrow.com webhook a bad token.

---

## 7. Launch day

- [ ] Go-live reset done (`DEPLOYMENT.md`): database and uploads wiped, admin re-created, live keys, settings, catalog and legal versions entered, `noindex` removed.
- [ ] Go/no-go meeting: every P0 above ticked, and each P1 either ticked or explicitly accepted with an owner and a date.
- [ ] Production deploy from the tagged release candidate on the droplet (Build images for production, then `scripts/backup/cron.sh`, `docker compose pull`, `docker compose up -d`). Migrations run at startup, and smoke checks pass: `/health/ready`, signup, login, a listing page, the sitemap, an OG image, and a test Stripe live charge that you then refund.
- [ ] Turn off `waitlist_mode`, or invite the waitlist in batches.
- [ ] Submit the sitemap to Google Search Console and Bing. Check `robots.txt` on the production host.
- [ ] Watch the API logs (`docker compose logs -f server`, errors and 429s), Admin → Emails (outbox), droplet memory and the CSP reports for the first 72 hours.
- [ ] Start the 14-day CSP clock (F-14). Book the follow-ups: CSP enforcement, the first backup restore after launch, and secret rotation.

---

## What changed since 2026-11-30

Closed or mostly closed:

| ID | Was | Now |
|----|-----|-----|
| O-1, O-5, O-6, O-7 (2026-12-07) | Cloudflare Worker + Container, managed Postgres with PITR, R2 | **One DigitalOcean droplet** for launch: compose stack behind Caddy, Postgres in a container, uploads in Spaces, nightly `scripts/backup/cron.sh` to a backup bucket (`docs/DEPLOYMENT.md`). The prod overlay now binds web and Postgres to loopback and passes `VITE_PLAUSIBLE_DOMAIN` to the web build. The droplet is Basic 1 GB / 1 vCPU (about USD 12/month with backups and Spaces); images are built by `.github/workflows/images.yml` and pulled (`docker-compose.droplet.yml`), and Prometheus waits for a resize. The Cloudflare guide is parked in `DEPLOYMENT-cloudflare.md`. The Privacy and Cookie drafts still name Cloudflare as host (L-6, L-7). |
| L-3 (part) | All template blanks needed counsel | Party blanks are filled by the parties (migration 072); custom NDA PDFs are checked for blanks; there is an admin reissue endpoint. Counsel blanks remain (above). |
| F-11 | Identity threshold not editable | Admin → Settings edits it. A database-backed test of the `IDENTITY_REQUIRED` gate is still worth adding. |
| F-12 | Traffic verification hidden | Plausible connector built (migration 073). GA not built (F-31). |
| F-16 | `new_metrics` never raised | Raised by the revenue import (`service/revenue.go`). |
| F-17 | Team seats not built | Built (migration 070). Not in the catalog or fees page (F-29, L-8). |
| F-18 (part) | No `aggregateRating` | Profile `AggregateRating` shipped. |
| F-19 | Seller token stays after a sale | Revenue handover built (migration 071). |
| F-28 | Every product needed a domain | Optional for browser extensions, mobile apps and API-only products, with an "unverified domain" badge. |
| P-4 | Loops multiply per instance | Advisory-lock leadership (`internal/leader`). |
| U-2 | No onboarding | Onboarding panel built; needs QA. |
| U-7 | Footer said "SaaS acquisitions only" | Positioning in `lib/positioning.ts`; the footer no longer says it. |
| Q-1 to Q-4 (2026-12-02) | CI red, ~230 files uncommitted, 15 Dependabot PRs open | golangci-lint clean; `csp-smoke` installs npm packages before Docker starts, and the smoke overlay drops the web bind mount; Zod's jitless mode is now set before any schema is built (every module imports `z` from `lib/zod-config`), which removed the `script-src` eval reports the smoke test then exposed; the working tree committed to `main` one feature per commit; Dependabot triaged (TS 7, ESLint 10, `@eslint/js` 10 and Node 25 closed against the pins; Actions, `x/net`, typescript-eslint, `@types/react`, alpine 3.24 and nginx 1.31 applied). pdfcpu 0.16 and Go 1.27 are held (D-1). |
| O-5, T-4, H-6 (prep) | Nothing written | Backup and restore scripts and runbook, k6 scripts, and the pentest scope exist. None has been run. |
| Runbooks | None | Six runbooks in `docs/runbooks/`. |

New this review: Q-5, D-1, L-7 to L-9, O-1, O-7, F-29 to F-32, H-7, H-8, U-8, U-9, T-2, T-5.

---

## Launch log

Record dated results here as they happen.

| Date | Item | Result |
|------|------|--------|
| | O-5 restore drill | recovery time: · recovery point: |
| | T-4 load test | search p95: · detail p95: · bid p95: · error rate: |
| | H-6 pentest | findings: · fixed: · accepted: |
| | L-1 / L-3 counsel sign-off | |

---

## Appendix: automated check results (2026-12-02)

| Check | Result |
|-------|--------|
| `go build ./...`, `go vet ./...` | Pass (Go 1.26.11) |
| `go test -short ./...` | Pass |
| `golangci-lint run ./...` (2.11.4, the CI pin) | 15 issues at review time; 0 after the Q-1 fixes |
| `govulncheck ./...` | 0 vulnerabilities affecting the code; 1 in a required module that isn't called |
| `npm run typecheck` | Pass |
| `npm run lint` | 0 errors, 1 warning (`react-refresh/only-export-components`; fixed since, now 0) |
| `vitest` | 57 files, 404 tests pass |
| `npm audit --omit=dev` | 0 vulnerabilities |
| OpenAPI drift (`openapi-types.ts` regenerated and compared) | No drift |
| GitHub Actions on `main` | At review time `server` (lint) and `csp-smoke` (`npm ci` EACCES) failed. Both were fixed on 2026-12-02 (see [What changed](#what-changed-since-2026-11-30)), and all four jobs pass on `main` (run 46978412444) |
| Dev database | 73 migrations applied. Legal versions in force are placeholders; v3 drafts are unpublished with brackets. Catalog: 8 products synced, no `buyer_pro_seat`. |
| Integration suite on a fresh scratch database | Not run this review (T-5) |
