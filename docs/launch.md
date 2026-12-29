# Launch checklist

**Date:** 2026-12-02 · **Scope:** the whole repo at `main` (`57956cb`) plus the uncommitted working tree (about 230 changed or new files: team seats, traffic verification, revenue handover, agreement fields, loop leadership, onboarding, a11y/mobile e2e, runbooks, load tests, backups).

This replaces `docs/launch-readiness.md` (2026-11-30). Item IDs are kept from that review so references in code, runbooks and `AGENTS.md` (L-3, L-4, O-5, O-6, H-6, T-4, F-19 …) still resolve. New items get new IDs.

## Verdict

**Not ready to launch.** The product goes past what most competitors ship at launch. Since the last review a lot was closed (see [What changed](#what-changed-since-2026-11-30)). What still blocks launch:

1. **Legal copy is not counsel-approved.** The Terms, Privacy, Acceptable Use and Cookie Policy in force are 177–511 character placeholders. Deal agreement templates are now complete drafts with no counsel blanks, but they were written without a lawyer and need review before launch (L-1, L-3).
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

- [ ] **L-1 · Counsel reviews and publishes the Terms, Privacy and Acceptable Use Policy.** The versions in force (v2) are still placeholders (Terms 511 characters, Privacy 304, Acceptable Use 267). **Done in engineering:** migration 076 replaces the 056 drafts with complete text written against the code: Terms (26 numbered sections: venue and broker role, eligibility and sanctions, listings, offers and auctions, LOI, agreements and e-signatures, escrow, fees via `{{success_fee_percent}}`/`{{escrow_fee_payer}}`, Pro and team seats, non-circumvention, suspension and appeal, deletion, disclaimers, liability cap, indemnity, arbitration with opt-out, general), Privacy (12 sections with legal bases, processor and independent-provider tables, retention schedule, GDPR and CCPA rights) and Acceptable Use (8 sections with enforcement as built). `LegalService.Publish` refuses a version that still has an all-capitals `[BLANK]`, the `> **DRAFT FOR LEGAL REVIEW` note, or an unknown `{{placeholder}}` (`409 LEGAL_HAS_PLACEHOLDERS`, each listed in the message and in `error.missing`). `SaveDraft` refuses `requires_reacceptance` on any kind but Terms and Privacy, and the `terms_updated` notice skips deleted accounts. **This text was written without counsel and must be reviewed by a lawyer before it is published.** Still open:
  - [x] `[COMPANY LEGAL NAME]` is **Lextures LLC** (migration 083 fills it in the unpublished Terms, Privacy, Acceptable Use and Cookies drafts; the site footer says Product Exit is a Lextures LLC service).
  - [x] **No blanks left (migration 095):** the newest Terms, Privacy and Acceptable Use drafts are complete. Where a fact wasn't known the text works without it: governing law is "the state in which Lextures LLC is organised", arbitration is remote or near the member, and the postal address is given on request. Naming the state, address and any EU/UK representative is still better; edit the draft in `/admin/legal`. Before 095 the open facts were: `[REGISTERED ADDRESS]` (Terms, Privacy), `[ENTITY TYPE AND PLACE OF FORMATION]`, `[GOVERNING LAW]` and `[ARBITRATION VENUE]` (Terms), `[EU AND UK REPRESENTATIVE]` and `[DATABASE HOSTING PROVIDER]` (Privacy; now DigitalOcean, see L-6).
  - [ ] Counsel review and sign-off, including the choices made in the draft: AAA arbitration with a 30-day opt-out, liability cap (greater of 12 months' fees or US$100), 12-month non-circumvention with the success fee owed, 2-year confidentiality, prohibited business categories, and the retention periods the code doesn't enforce yet (see L-6).
  - [ ] Publish from `/admin/legal` right after the go-live reset, effective at once with no re-acceptance, since no accounts exist then (L-9, `docs/runbooks/legal-publish.md`); delete the draft note first. Never edit migrations 056 or 076.
- [ ] **L-3 · Deal agreement templates: lawyer review of the complete drafts.** The engineering half is done (2026-12-03): the 11 `[…: to be agreed by the parties]` blanks in `service/agreement_text.go` are replaced with complete wording, so **no template has a counsel blank** and in production a deal can be signed once the parties fill their details in the deal room (names and addresses, company details for a share sale, governing law, target close). Excluded assets and assumed liabilities, both warranty sets, IP warranties, IP the seller keeps (with contractor assignments), indemnities and liability limits (cap = what the seller receives, 12-month warranty claims, fundamental and tax warranties to the limitation period), data protection, disputes (good-faith talks, escrow money under Escrow.com's process, then the courts of the governing-law place) and the transition fee and deadline (included in the price; 14 days after funding) are written as defaults the parties can change in writing. Governing law stays a party field (`[GOVERNING LAW]`, no longer a counsel blank). **The wording is a complete draft written without counsel: a lawyer must still review it** before launch, in particular: the liability cap and claim periods, the default that prepaid customer periods give no price adjustment, the buyer paying transfer taxes, the 14-day handover deadline, the 3-year confidentiality term, exclusive jurisdiction of the governing-law courts, and the "full title guarantee" wording in the IP assignment. **After deploy, run `POST /admin/deals/agreements/reissue`** so unsigned agreements of open deals pick up the new text (signed text never changes).
  - [x] Built-in NDA (`service/nda_text.go`): governing law and jurisdiction added without a blank: the law and courts of the place where the disclosing party (the seller) resides or has its principal place of business, plus injunctive relief anywhere. Existing signatures keep the text they signed. Lawyer review still needed.
  - [x] LOI text (`service/loi_text.go`, now version 2): binding clauses listed (exclusivity, confidentiality, costs, ending the letter, governing law and disputes, signatures); exclusivity ends early only if the buyer walks away; governing law is the parties' choice. Lawyer review still needed.
  - [x] E-signature consent (`ESignConsentText`, `service/signing.go`, version `2026-12-03.1`): full ESIGN disclosures (scope, paper copies free from support@productexit.com, withdrawal and its consequences, keeping the email current, hardware and software, re-consent if requirements change). The sign form shows it in a scrollable box. Lawyer review still needed.
- [ ] **L-6 · Sub-processor list, DPA and retention schedule in the Privacy draft.** Written in migration 076: the draft now names Cloudflare (incl. Turnstile and R2), the database host (blank), Resend, Sentry, Plausible, Stripe (Billing, Identity, Connect), Escrow.com, Checkr, GitHub, Paddle, Lemon Squeezy and the Have I Been Pwned range lookup, and covers signature records and executed PDFs kept after deletion, team-seat visibility (members see the owner's name; the owner sees members' display names and the emails of open invitations, not members' emails), Plausible Stats keys and imported traffic, seller revenue connections held for earnouts, the referral signup-IP HMAC, daily listing-view hashes and email suppression records. Still open:
  - [x] *(Done in the drafts by migration 095.)* **Hosting moved to DigitalOcean (2026-12-07).** The draft's sub-processor table (migration 076) lists Cloudflare for "hosting and delivery of the site and API … and file storage (R2)", and §16.1 of the Terms names Cloudflare. Before publishing, change the table so DigitalOcean (droplet, database and Spaces file storage, plus backups) is the host, and Cloudflare remains only for Turnstile bot checks (and DNS, if you keep it there). Edit the draft in `/admin/legal`, never migration 076.
  - [ ] *(Done for Privacy by migration 095; the Cookie Policy draft still needs it.)* **No Sentry and no site analytics at launch (2026-12-07).** Remove Sentry from the draft's processor table and its error-report retention, and Plausible as the site's analytics provider, from the Privacy draft and the Cookie Policy draft (migration 078). Keep Plausible where it describes the sellers' traffic connector (the Stats API key a seller provides and the traffic imported with it). Edit the drafts in `/admin/legal`, never the migrations. Put them back in a new version if either is turned on later.
  - [ ] Confirm the processor data processing terms (DPAs) are accepted with DigitalOcean, Cloudflare (Turnstile), Resend and Stripe; the draft says they are in place.
  - [ ] *(Since migration 095 the Privacy draft promises only what the code and the backups keep; check the backup bucket's lifecycle rule deletes within about two months. Before that:)* Implement or approve the retention periods the code doesn't enforce today: valuation leads 2 years, expired sessions 90 days, failed sign-ins 1 year, deal and listing records 7 years after they end, billing/referral/tax records 7 years, server logs and error reports 90 days, backups 35 days (set the backup bucket's lifecycle rule to match, `runbooks/backup-restore.md`). Only notifications (90 days), raw listing views (30 days), exports (7 days), proof-of-funds files (30 days after review), unconfirmed digest signups (30 days), rate-limit counters and the 14-day deletion grace are enforced by code now.
- [ ] **L-7 · Cookie Policy and notice versus the `ref` cookie.** Engineering done: `GET /r/{code}` no longer sets a cookie. It redirects to `/signup?referral=<code>`, the SPA keeps the code in `sessionStorage` for the tab and sends it as `referralCode` on signup, and a leftover `ref` cookie is expired. "Essential cookies only, informational banner" is true again. A full Cookie Policy draft (migration 078) inventories every cookie and browser-storage key. **Still open:** counsel review of that draft (blanks: company legal name, privacy contact, and the consent position for embedded video players, which load when a listing shows the video), then publish it from `/admin/legal`. The Privacy Policy draft (migration 076) already describes the referral code as session storage. **Hosting change:** the draft's "Security checks (Cloudflare)" paragraph says the site is served through Cloudflare. On the droplet it isn't (Caddy serves it directly), so only Turnstile's widget on signup, login, valuation and the newsletter remains; rewrite that paragraph in the draft before publishing and list what Turnstile stores.
- [ ] **L-8 · Fees page doesn't cover team seats.** `buyer_pro_seat` add-ons (migration 070) are a paid product, but they're not in `legalPlaceholders` (`service/legal_fees.go`) or the fees text. AGENTS.md requires every paid product to be reflected there. Add a placeholder and a new fees version, or don't sell seats at launch. Note that there is **no `buyer_pro_seat` row in the catalog** yet. **Done in engineering:** `{{team_seats}}` lists the seats each Pro plan on sale includes and each seat add-on on sale (active and synced), and otherwise says "Extra seats: Not on sale at the moment."; migration 079 loads the fees page plus a "Team seats" section as an unpublished draft. Still open:
  - [ ] Decide the seat price and create and sync the `buyer_pro_seat` catalog row (F-29), or launch without extra seats (the page then says they are not on sale).
  - [ ] Publish the fees draft from `/admin/legal` (set its effective date first). Never edit migrations 056 or 079.
- [ ] **L-5 · Counsel memo on regulatory position.** The briefing for counsel is [`docs/legal/regulatory-position.md`](legal/regulatory-position.md). It covers broker licensing (including share sales and the §15(b)(13) M&A-broker exemption), money transmission, sanctions and referral-reward tax, and ends with a decision checklist. What's in code: the 18+ attestation and country of residence. The sanctioned-country list is now `platform_settings.sanctioned_residence_countries` (migration 080; it fails closed to CU/IR/KP/SY). It is checked at offer, counter-offer, bid, deal open, escrow start and referral payout. Still open, for counsel and the owner:
  - state broker-licensing list, and what that means for the managed sale;
  - share sales: allow, limit or disable;
  - sign-off on the money-transmission invariants;
  - the list's content (Syria's program was revoked in 2025; RU/BY?);
  - SDN screening, region blocks (Crimea/DNR/LNR) and an IP signal;
  - 1099-NEC treatment ($2,000 threshold from 2026), a W-8 path, and encrypting stored W-9s.
- [ ] **L-9 · Publish counsel versions with `requires_reacceptance` where needed.** Procedure, timeline and checks: [`docs/runbooks/legal-publish.md`](runbooks/legal-publish.md). The publish path is verified and tested (`legal_publish_test.go`: 14-day rule, notice to every non-suspended account, the switchover at the effective date, the no-re-acceptance path, only Terms and Privacy gate). Re-acceptance is only for Terms and Privacy, and only if real accounts exist when you publish (the runbook has the count query): with none, publish without it, effective at once, and the 14 days don't apply. Otherwise set the effective date to the day before launch at 12:00 UTC and publish by that date minus 14 days. Remaining steps:
  - [ ] Pick the launch date and fill in the runbook's timeline (counsel sign-off, rehearsal on the droplet before the go-live reset, production publish). With no staging, the rehearsal's versions are wiped by the reset, and the real publish happens on an empty database, so it can take effect at once without re-acceptance.
  - [ ] Rehearse the whole runbook on the droplet before the go-live reset, with the final texts; record the date in the [launch log](#launch-log).
  - [ ] Publish in production; record the version numbers and dates in the launch log.
  - [ ] Code fixes, small: `repos.QueueTermsUpdated` (`repos/legal.go`) also queues notices to deleted (anonymised) accounts, which fail against their `@productexit.invalid` address (add `AND u.deleted_at IS NULL`); and the signup page keeps the legal list cached for 10 minutes, so a form loaded before the effective moment gets `TERMS_NOT_ACCEPTED` until reloaded (invalidate `['legal','list']` on that error in `signup-page.tsx`).

### Operations and deployment

- [ ] **O-1 · Provision and deploy production on DigitalOcean** (`docs/DEPLOYMENT.md`). **Production only, no staging:** one **1 GB / 1 vCPU** droplet (about USD 6/month, 2 GB swap). Until launch it is the test environment (test partner keys, Escrow.com sandbox set explicitly, waitlist on, `noindex`); every check below marked "before launch" runs there, then the **go-live reset** (`DEPLOYMENT.md`, "Before launch: test, then reset") wipes the database and uploads bucket before real users arrive. Images are built by `.github/workflows/images.yml` and pulled from GHCR (`docker-compose.droplet.yml`): the droplet is too small to build. Each droplet has a reserved IP, a Cloud Firewall (22, 80, 443 only), Caddy for TLS, Postgres in the compose stack, its own Spaces uploads bucket, its own `.env` and hostname. Work through every box under "What is not verified" in `DEPLOYMENT.md`, including a rollback and a reboot.
- [ ] **O-3 · Check that per-IP limits see real client addresses** on the droplet before launch. `legal_acceptances.ip` for a test signup should be your address, including when you send a forged `X-Forwarded-For` (`TRUSTED_PROXIES=172.16.0.0/12` behind Caddy; steps in `DEPLOYMENT.md`, "Verifying client IPs"). Keep Cloudflare's proxy off the domain, or the API sees Cloudflare's addresses. Decide whether to raise `signup_ip` for offices and carrier-grade NAT.
- [ ] **O-5 · Backups and a restore drill.** `scripts/backup/backup.sh`, `restore-drill.sh` and `docs/runbooks/backup-restore.md` exist; they haven't been run against staging. On the droplet, Postgres runs in a container with no point-in-time recovery, so the backups are the recovery plan: install `scripts/backup/cron.sh` as a daily cron job (dump uploaded to a Spaces backup bucket in another region with its own key, uploads bucket mirrored), run it before every deploy, turn on DigitalOcean droplet backups as an extra, and alert when no dump appears in 26 hours. Recovery point is up to 24 hours; move to every 6 hours or managed Postgres once deals are funded. Run the drill on your laptop (there is no staging), never the production database, and record the recovery time and recovery point in the [launch log](#launch-log).
- [ ] **O-6 · Wire up monitoring** (`docs/MONITORING.md`). **Launch runs without Sentry, Prometheus or Plausible** (decided 2026-12-07: `SENTRY_DSN`, `METRICS_TOKEN`, `VITE_SENTRY_DSN` and `VITE_PLAUSIBLE_DOMAIN` stay unset). Instead: outside uptime checks on `/health/ready`, `/` and one listing page; DigitalOcean CPU, memory and **disk** alerts; a dead-man's-switch on the backup cron; a daily `ERROR` log check and a weekly look at Admin → Emails (`MONITORING.md`, "At launch"). Nothing alerts on errors or a hung background loop until server-side Sentry (free tier; recommended once real money moves) or Prometheus (after a resize to 2 GB) is added.
- [x] **O-7 · Use a direct or session-mode database connection.** Loop leadership (`internal/leader`) holds session advisory locks on one dedicated connection, so a transaction-mode pooler breaks it. On the droplet the API connects straight to the Postgres container over the compose network (no TLS needed, nothing leaves the host). If you later move to DigitalOcean Managed Postgres, use its direct port, not the PgBouncer pool, with `sslmode=verify-full`.
- [ ] **O-8 · Partner accounts in production.** Work through the [configuration checklist](#5-launch-configuration-checklist) below.

---

## 2. Bugs and inconsistencies

New bugs found during QA get the next free number (B-29 onward).

- [ ] **B-27 · Marketplace sort bar overflows on phones** (found in U-2). Signed in or not, at 390 px the "Save search / Sort by / select" row in `pages/marketplace-page.tsx` (`Listings`, the `flex items-center gap-3` div) is 404 px wide, so the page scrolls sideways. `flex-wrap` on that div fixes it. Not changed in U-2 because the file had other uncommitted edits in progress.
- [ ] **B-28 · Chart values are mouse-only for sighted keyboard users** (found in U-5). The MRR, movement and profit charts (`features/listing/mrr-chart.tsx`) and the Studio views chart (`features/analytics/panel.tsx`) show each bar's value only in a hover tooltip. Screen readers get a `sr-only` table, but a keyboard user who can see the screen has no way to read a month's figure. Make the bars focusable (or add a "Show as table" toggle) so the tooltip opens on focus too. The hover handlers carry an `eslint-disable` that points here.

> B-17's default OG image (`public/og-default.png`, 1200×630) is now generated from the logo mark and brand tokens (U-8); it needs the owner's sign-off on the art.

---

## 3. Missing features and decisions

### Needed for launch or right after (P1)

- [ ] **F-3 · Support.** Engineering side done: `/help` lists four help articles (guides tagged `help`: `/guides/deal-room`, `/guides/escrow-steps`, `/guides/disputes`, `/guides/contacting-support`), linked from the deal room, the escrow card and the "Raise an issue" form; `docs/runbooks/support.md` has the inbox checklist, a rota template, proposed response targets (S1 4 business hours, S2 1 business day, S3 2 business days), escalation, canned replies and staff rules. **Owner:** set up and staff `support@productexit.com` (helpdesk, SPF/DKIM/DMARC), name the rota and business hours, confirm the targets (the public article says "usually within one business day"), and decide on a `security@` address or `security.txt` (security reports go to support today). Support staff two-factor is not enforced on staff read routes (H-7).
- [ ] **F-5 · Launch-day supply.** Waitlist mode is built (Admin → Waitlist; `waitlist_mode` is `false` in dev). Recruit and vet the first sellers and real listings before turning it off. Test listings made on the droplet before launch are removed by the go-live reset (`DEPLOYMENT.md`); recruit real sellers to list after it.
- [ ] **F-13 · Escrow.com steps happen on Escrow.com.** Product Exit doesn't push handover progress to Escrow.com, which needs partner approval and the `As-Customer` header. Make sure the deal room and the help page say clearly that both parties agree, pay, ship, receive and accept **on Escrow.com**. Help-page part done: `/guides/escrow-steps` (linked from `/help` and the deal room's escrow card) says so, and the deal room no longer claims raising an issue pauses Escrow.com.
- [ ] **F-29 · Sell team seats, or hide them.** Team seats are built (migration 070), but there is no `buyer_pro_seat` add-on in the catalog, so only the plan's `metadata.seats` applies. Decide the price, create and sync the catalog row, and update the fees page (L-8). Otherwise make sure `/account/team` doesn't advertise seats you can't buy. **Done:** `/account/team` shows "Add seats" only for add-ons that are active and synced, and the fees page follows the catalog (L-8). Only the price and the catalog row remain.
- [ ] **F-30 · Escrow.com broker approval for real money.** Check the success fee (`success_fee_bps` = 150, 1.5%, migration 075) and `escrow_fee_payer` (`buyer`) against the broker agreement Escrow.com signs.

### Decide before launch (P2 and P3)

| ID | Item | Status and decision |
|----|------|---------------------|
| F-14 | CSP enforcement | Enforcing since the December 2026 security review. Reports still go to `/api/v1/csp-report`. |
| F-18 | Reviews | `aggregateRating` on profiles is done. Pagination beyond 50 reviews and dev-seed reviews are not built. Fine at launch volume. |
| F-20 | Stripe Tax / VAT | `billing_automatic_tax` is off. Register Stripe Tax where you have nexus first. Finance must decide whether launch prices include tax. |
| F-21 | Broker-fee invoices and seller-note fee billing | Both are off (`broker_fee_invoicing`, `seller_note_fee_billing`). Decide with finance. New seller notes need no fee billing: the whole fee is collected at closing. |
| F-22 | Moderation staffing | Queues exist for listings, disputes, message reports, review reports, proof of funds and flags. Name who works them and how fast (SLA). |
| F-24 | Search quality | `ILIKE` over name, tagline, category and stack: no description, no ranking, no typo tolerance. Fine at launch; move to `tsvector` or `pg_trgm` later. |
| F-31 | Google Analytics traffic verification | Not built. Plausible is built (F-12). Leave GA out of Studio, as it is now. |
| F-32 | Built-in NDA governing law | Done in code (L-3): the law and courts of the seller's place of residence or business, no blank. Needs the same lawyer review as L-3. |

---

## 4. Improvements

### Security hardening

- [ ] **H-6 · External penetration test** on the droplet before the go-live reset (test keys only), and in any case before the first real-money deal. The scope is written (`docs/security/pentest-scope.md`); fill in the `<placeholders>`, book a tester, and fix or accept the findings.
- [ ] **H-2 · Escrow.com webhooks are unsigned.** The path token is the only check, mitigated because the body is only used to choose what to re-fetch. Rotate on a schedule (`runbooks/webhook-secret-rotation.md`), and confirm the token appears in no log: nginx skips that location, and Caddy's access log stays off.
- [ ] **H-7 · Admins and support use two-factor.** It is enforced for admin routes. Make support staff turn it on as well, and check the admin list on the production database.
- [ ] **H-8 · Rotate every secret that has been in a dev `.env`** before production. Production config refuses known shipped values, but not values pasted into a teammate's machine.

### Product and UX

- [x] **U-2 · Onboarding QA.** Walked through as new buyers and sellers on `make dev` with review mode off/first listing/all, `publish_requires_kyc` on and off, an unconfirmed email, the escrow fee payer, early access and waitlist mode (2026-12-03). Fixed: a listing in review showed the checklist as "To do"; KYC and review mode were never mentioned (now `publishRequiresKyc` and `listingReviewMode` on `GET /settings`); the checklist step used only the listing status, not the server's `readyCount`/`readyTotal`; no email-confirmation step; the fee step promised a plan-dependent rate and left out who pays Escrow.com; the identity link missed `#profile-identity`; the watch step promised price alerts nothing raises; the seller panel never hid itself and said "1 steps". Unit tests in `features/onboarding`, e2e `e2e/onboarding.spec.ts` (`--project=onboarding`). B-27 logged.
- [ ] **U-5 · Accessibility.** Automated half done (2026-12-03): `npm run test:e2e:a11y` now runs in CI (the `csp-smoke` job, against the prod web image). It scans every public, Studio, deal-room and admin page at 1280 and 390 px, and `e2e/a11y-flows.spec.ts` does a keyboard-only pass with axe on each state of signup (with a failed submit), a listing and the offer form, the counter-offer dialog and accepting an offer, deal-room signing, and the Studio checklist with a step open. jsx-a11y is now `strict`. Fixed: the shared submit button and "Sign agreement" disabled themselves while pending, dropping focus to the page (now `aria-disabled`); focus fell to the page after sending an offer, after signing an agreement, and on Cancel/Accept in the seller's offer decision (now moved to the offer summary, the "Signed by you" status, the contract and Accept); orange count badges failed contrast (`orange-600` to `orange-700`); non-option rows inside the search and category listboxes. B-28 logged. **Left for a person** (details in `clients/web/e2e/README.md`, "Manual accessibility pass"): with VoiceOver plus Safari (macOS and iOS) and NVDA plus Firefox, check that signup reads each label, the password hint and the error; the listing's heading order in the rotor, and that offer errors are announced without moving focus; dialog titles are announced on open; the deal room reads the status, the agreement texts and "Signed by you" after signing; the Studio checklist reads each step as done or to do, the buttons' expanded state and the progress value; the rate-limit toast is read once; and that Safari's own Tab behaviour (Option+Tab for links) reaches the same controls.
- [ ] **U-6 · Mobile.** `e2e/mobile.spec.ts` exists. Also test real iOS Safari and Android Chrome on the Studio, deal room and data room, which use heavy tables and sidebars.
- [ ] **U-8 · Brand assets.** Built: `clients/web/scripts/brand-assets.mjs` (Playwright Chromium, Inter from fontsource, the path in `public/brand/mark.svg`) regenerates `og-default.png`, `favicon.svg`, `favicon.ico` (16/32/48), `apple-touch-icon.png`, `icon-192/512.png`, `icon-maskable-512.png` and the mark the per-listing OG card embeds (`server/internal/service/og_mark.png`); run `cd clients/web && node scripts/brand-assets.mjs` after a logo change. The manifest has a maskable icon, and listing OG cards use the brand navy and purple. Left: **the owner must approve the art** (the mark is wide, so the 16 px favicon is coarse; a simplified small-size glyph would help).
- [ ] **U-9 · Empty states at launch.** Built: a shared `EmptyState` (`components/empty-state.tsx`) on the homepage (an empty marketplace shows buyer and seller panels instead of "0 listings" and an empty grid; a filtered search offers "Save this search"), the category pages, `/sold` (one panel until the first public sale), the watchlist, saved searches and offers. Buyer calls to action switch to the waitlist while `waitlist_mode` is on. The featured strip and success stories already hide when empty. Category intros for all 25 categories ship in `server/content/categories/*.md` and fill, at startup, only rows still holding migration 025's placeholder (never an admin's edit). Empty category pages stay indexable with the intro as content. **Open (owner):** decide the digest's empty-week rule. Today an empty week sends nothing, so early subscribers can wait weeks for a first issue; we recommend a short launch issue (guide, valuation link, "list yours") when a week has no listings, sent only for the first few weeks.

### Testing

- [ ] **T-2 · Run the money-path e2e** (`npm run test:e2e:money`) against the droplet before the go-live reset with the Escrow.com stub, and once by hand against the real Escrow.com sandbox. CI runs only the CSP project.
- [ ] **T-4 · Load test.** The k6 scripts are in `loadtest/k6` (search, listing detail, auction bidding). Run them against the droplet before the go-live reset, tune the thresholds (they are starting points, not SLOs), and record the results in the [launch log](#launch-log). Include the last minute of an auction (anti-sniping extension under contention) and the capacity of the 1 GB droplet (watch memory and swap during the test; resize to 2 GB if it swaps under the expected launch load).
- [ ] **D-1 · Held dependency upgrades.** Dependabot #9, pdfcpu 0.11 → 0.16 (five minor versions): pdfcpu watermarks data-room PDFs and merges custom NDAs into executed copies, so run the `dataroom` and `executed` tests and open a stamped PDF by hand before merging. Dependabot #13, Go 1.26 → 1.27: change the `toolchain` line in `go.mod` and both Dockerfiles together (`TestDockerfilesUseTheGoModToolchain`), move `golangci-lint` in `ci.yml` to a release built with Go 1.27 (v2.11.4 refuses it), then re-run the tests and `govulncheck`. #13 was merged into the Dockerfiles alone, so production images ran 1.27 while CI tested 1.26; they are back on 1.26.12. Neither blocks launch.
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
- [ ] Stripe live: `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`. The endpoint `/api/v1/webhooks/stripe` is subscribed to `identity.*`, `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.expired`, `invoice.paid`, `customer.subscription.updated`, `customer.subscription.deleted`, `charge.refunded` and `charge.dispute.*` (`created`, `updated`, `funds_withdrawn`, `closed`).
- [ ] Stripe Identity enabled on the live account.
- [ ] Stripe Connect OAuth: **not needed, leave unset.** Sellers paste a read-only Stripe key, because Stripe refuses `scope=read_only` to platforms. Only if Stripe support allows it: `STRIPE_CONNECT_CLIENT_ID` (live), redirect URI `<site>/api/v1/oauth/stripe/callback`, `/api/v1/webhooks/stripe/connect` with `account.application.deauthorized`, `STRIPE_CONNECT_WEBHOOK_SECRET`.
- [ ] Billing catalog synced to live Stripe (a price id on every row): `listing_plan_plus`, `listing_plan_premium`, `featured_7d`, `featured_30d`, `buyer_pro_monthly`, `buyer_pro_annual`, `valuation_report`, `dd_review`, plus `buyer_pro_seat` if selling seats (F-29). Prices match the fees page.
- [ ] Checkr: production key, package and webhook secret. Otherwise make sure background checks are hidden (starting one returns 503).
- [ ] GitHub App (production): callback `<site>/github/callback`, "request user authorization during installation" on, webhook `/api/v1/webhooks/github` with a secret.
- [ ] Plausible: not used for the site's own analytics at launch. The sellers' traffic connector (F-12) still calls Plausible's Stats API with each seller's own key; leave `PLAUSIBLE_API_BASE` unset (plausible.io).
- [ ] Cloudflare Turnstile: `TURNSTILE_SITE_KEY` and `TURNSTILE_SECRET_KEY`. Production returns 503 on signup and login without them.

**Platform settings to decide** (current dev values in brackets)
- [ ] `success_fee_bps` [150 = 1.5%, migration 075; Premium no longer lowers it], `escrow_fee_payer` [`buyer`], `min_inspection_days` [7], `loi_threshold_cents` [5,000,000 = $50k]
- [ ] `publish_requires_kyc` [false]. **Recommend true** for launch.
- [ ] `listing_review_mode` [`off`]. **Recommend `all`** for launch, then `first_listing`.
- [ ] `identity_required_amount_cents` [1,000,000 = $10k] (Admin → Settings)
- [ ] `listing_plans` fees and homepage days, `early_access_hours` [48], `free_saved_search_limit`, `free_watchlist_limit`, `offer_max_rounds`, `offer_default_expiry_days`
- [ ] `supported_currencies` [USD, EUR, GBP, AUD, CAD]: confirm Escrow.com settles each one for your account.
- [ ] `billing_automatic_tax`, `broker_fee_invoicing`, `seller_note_fee_billing` [all false] (F-20, F-21)
- [ ] `rate_limits` overrides, especially `signup_ip`. `password_breach_check` [default true].
- [ ] `waitlist_mode` for the soft-launch period (F-5)
- [ ] `referral_hold_days`, `review_window_days`, `review_publish_after_days`, `billing_grace_days`, `digest_batch_per_minute`, and the weekly email times (Admin → Weekly emails)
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
| O-1, O-5, O-6, O-7 (2026-12-07) | Cloudflare Worker + Container, managed Postgres with PITR, R2 | **One DigitalOcean droplet** for launch: compose stack behind Caddy, Postgres in a container, uploads in Spaces, nightly `scripts/backup/cron.sh` to a backup bucket (`docs/DEPLOYMENT.md`). The prod overlay now binds web and Postgres to loopback and passes `VITE_PLAUSIBLE_DOMAIN` to the web build. The droplet is Basic 1 GB / 1 vCPU (about USD 12/month with backups and Spaces); images are built by `.github/workflows/images.yml` and pulled (`docker-compose.droplet.yml`), and Prometheus waits for a resize. The Cloudflare deployment code and guide were removed on 2026-12-17. The Privacy and Cookie drafts still name Cloudflare as host (L-6, L-7). |
| L-5 (part) | A hard-coded CU/IR/KP/SY block at `openDeal` only, and no memo | A counsel briefing (`docs/legal/regulatory-position.md`). The list is a platform setting (migration 080) and is checked at offer, counter-offer, bid, deal open, escrow start and referral payout. Counsel's decisions remain. |
| L-3 (part) | All template blanks needed counsel | Party blanks are filled by the parties (migration 072); custom NDA PDFs are checked for blanks; there is an admin reissue endpoint. The 11 counsel blanks now have complete draft wording (2026-12-03), so filled agreements sign in production; NDA governing law, LOI v2 and full ESIGN consent done. Lawyer review and a reissue after deploy remain (above). |
| F-3 (part) | No help articles, inbox plan or response target | Help articles on the deal room, escrow steps, disputes and contacting support (guides tagged `help`, linked from `/help` and the deal room); `docs/runbooks/support.md`. Staffing the inbox, the rota and confirming targets remain (owner). |
| F-11 | Identity threshold not editable | Admin → Settings edits it. A database-backed test of the `IDENTITY_REQUIRED` gate is still worth adding. |
| F-12 | Traffic verification hidden | Plausible connector built (migration 073). GA not built (F-31). |
| F-16 | `new_metrics` never raised | Raised by the revenue import (`service/revenue.go`). |
| F-17 | Team seats not built | Built (migration 070). Not in the catalog or fees page (F-29, L-8). |
| F-18 (part) | No `aggregateRating` | Profile `AggregateRating` shipped. |
| F-19 | Seller token stays after a sale | Revenue handover built (migration 071). |
| F-28 | Every product needed a domain | Optional for browser extensions, mobile apps and API-only products, with an "unverified domain" badge. |
| P-4 | Loops multiply per instance | Advisory-lock leadership (`internal/leader`). |
| U-2 | No onboarding | Onboarding panel built and QA'd: steps come from server state and follow KYC, review mode, email confirmation, fees and early access (2026-12-03). |
| U-8 (part) | Placeholder OG image, slate/green listing cards | Brand assets generated by `scripts/brand-assets.mjs`; listing cards in brand colours with the mark. Needs the owner's approval. |
| U-7 | Footer said "SaaS acquisitions only" | Positioning in `lib/positioning.ts`; the footer no longer says it. |
| L-1, L-6 (part) | Drafts full of `[BRACKETED]` points; publishing didn't check for them | Complete Terms, Privacy and Acceptable Use drafts (migration 076), written without counsel; 7 unknown-fact blanks left. Publishing refuses blanks, the draft note and unknown `{{placeholders}}`. Needs counsel review and publishing. |
| L-8, F-29 (part) | Fees page silent on team seats; `/account/team` offered unsynced add-ons | `{{team_seats}}` and a fees draft (migration 079); the team page offers only purchasable add-ons. Price, catalog row and publishing remain. |
| L-7 (part) | `/r/{code}` set a non-essential `ref` cookie; no Cookie Policy draft | No cookie: the code travels in the signup URL and `sessionStorage`. Cookie Policy draft in migration 078; needs counsel and publishing. |
| Q-1 to Q-4 (2026-12-02) | CI red, ~230 files uncommitted, 15 Dependabot PRs open | golangci-lint clean; `csp-smoke` installs npm packages before Docker starts, and the smoke overlay drops the web bind mount; Zod's jitless mode is now set before any schema is built (every module imports `z` from `lib/zod-config`), which removed the `script-src` eval reports the smoke test then exposed; the working tree committed to `main` one feature per commit; Dependabot triaged (TS 7, ESLint 10, `@eslint/js` 10 and Node 25 closed against the pins; Actions, `x/net`, typescript-eslint, `@types/react`, alpine 3.24 and nginx 1.31 applied). pdfcpu 0.16 and Go 1.27 are held (D-1). |
| O-5, T-4, H-6 (prep) | Nothing written | Backup and restore scripts and runbook, k6 scripts, and the pentest scope exist. None has been run. |
| Runbooks | None | Six runbooks in `docs/runbooks/`. |
| U-5 (part) | `a11y.spec.ts` not in CI; no keyboard checks | axe on the five flows at desktop and phone width, keyboard-only Playwright specs, CI in `csp-smoke`, jsx-a11y strict; focus-loss and contrast fixes. The screen-reader pass remains (manual). |
| U-9 (part) | Empty homepage, category, `/sold` and buyer lists; one-line placeholder category intros | Empty states with buyer and seller calls to action; intros for every category shipped in `server/content/categories`. The digest's empty-week rule is the owner's call. |
| L-9 (prep) | No procedure for publishing legal versions | Runbook `docs/runbooks/legal-publish.md` and publish/switchover tests. Publishing itself still waits for counsel (L-1). |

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
| | L-9 legal publish | rehearsal on the droplet: · production publish (versions, re-acceptance yes/no): · effective: · notice outbox drained: |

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
