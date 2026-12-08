# Playwright

Two projects, so the CI CSP job does not run the money flows.

| Command | Project | Target |
|---------|---------|--------|
| `npm run test:e2e` | `csp` | Prod web image. CSP lives in nginx, so Vite on :5173 does not exercise it. |
| `npm run test:e2e:a11y` | `a11y` (`@a11y`) | `make dev` by default (`E2E_A11Y_URL`, then `E2E_BASE_URL`, then `http://localhost:5173`). |
| `npm run test:e2e:money` | `money` (`@money`) | `make dev` by default (`http://localhost:5173`). |

`npm run test:e2e` is what `.github/workflows/ci.yml` runs. It passes `--project=csp`.

## CSP smoke

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml -f docker-compose.smoke.yml up --build -d
cd clients/web && npm run test:e2e
```

`E2E_BASE_URL` overrides the CSP target (default `http://localhost:3000`). `E2E_PASSWORD` overrides the demo password (default `productexit-demo`).

## Money flows

Needs the dev stack (`make dev`): demo users Priya and Marcus, `SKIP_EMAIL_VERIFICATION=true` (signup is already verified), and Turnstile unset (a site key skips the signup test, because the widget cannot be solved here). `listing_review_mode` must stay `off` so publish goes live. The API must not be `APP_ENV=production`: the purchase templates still contain blanks, and production refuses those signatures.

```bash
make dev
cd clients/web && npm run test:e2e:money
```

`E2E_MONEY_URL` overrides the money target. If it is unset, `E2E_BASE_URL` is used, then `http://localhost:5173`.

What runs:

- **Signup → publish.** A new address signs up in the browser, then the test creates a pre-revenue listing and publishes the basic plan. The verify-email link is not clicked: with `SKIP_EMAIL_VERIFICATION` the account is verified, and the raw token is only in the email. The new user row is left in place (deletion is a grace period). The product is removed afterwards.
- **Offer → counter → accept → sign.** A fresh fixed-price listing under the letter-of-intent threshold. Marcus offers, Priya counters, Marcus accepts, both sign in the deal room. The deal is asserted at `awaiting_funding`.
- **Auction bid.** A fresh 3-day auction (the shortest duration the Studio API allows). Marcus bids and the page shows he is leading. The closer is not run: `ends_at` is set from `auction_rules.durationsDays`, not from the request, and waiting out three days would hang the test. The reserve is above the bid, so a later close would not open a deal.

Publishing requires a passed domain check. The API only passes that when a public TXT record matches, so the tests write the same `product_sources` / `product_verifications` rows `CheckDomain` would. That uses `docker compose exec` into the `make dev` Postgres, or `psql` when `E2E_DATABASE_URL` is set. Products that received an offer or a bid are deleted the same way; the Studio API refuses to delete those.

## Escrow stub

Funding, handover and completion run only when `E2E_ESCROW_STUB_URL` is set (for example `http://127.0.0.1:8099`). Without it the offer test stops at `awaiting_funding` and does not call Escrow.com.

```bash
cd clients/web
npm run e2e:escrow-stub
```

Restart the API with the same basic-auth identity and a base URL the server can dial. From Docker (`make dev`):

```bash
ESCROW_API_EMAIL=api@productexit.test \
ESCROW_API_KEY=test-key \
ESCROW_API_BASE=http://host.docker.internal:8099 \
make dev
```

The stub defaults are that email and key (`ESCROW_STUB_PORT` defaults to 8099). If a real Escrow.com key is stored in the admin portal it overrides the environment, and the stub will not be used. `POST /e2e/transactions/:id/fund` and `.../release` move the transaction; the test then uses **Check status** and a reload so the deal room mirrors it.

```bash
E2E_ESCROW_STUB_URL=http://127.0.0.1:8099 npm run test:e2e:money
```

With the stub, the offer test continues: fund → handover (seller marks every asset sent, buyer confirms) → inspection → release → `completed`, and the listing is `sold`.

## Accessibility scan

`npm run test:e2e:a11y` (one worker) runs axe (`@axe-core/playwright`, WCAG 2.1 A and AA tags; helpers in `e2e/fixtures/a11y.ts`) on the marketplace, a listing, login, signup, help, the legal pages and the newsletter page, then signed in as Priya on Studio, her first Studio listing and her first deal room (each skipped if she has none). Public and signed-in pages are scanned at 1280 px and at 390 px. CI runs it in the `csp-smoke` job against the prod web image (`E2E_A11Y_URL=http://localhost:3000`).

`e2e/a11y-flows.spec.ts` (same project) walks the U-5 flows with the keyboard only (Tab, Shift+Tab, Enter, Space, Escape) and runs axe on every state at both widths:

- **Signup:** the first Tab is the skip link and Enter moves focus to `main`; the fields come in reading order with a visible focus indicator; the password hint is the field's description; a failed submit (the API answer is stubbed, so no account is made) shows an alert and focus stays on the button.
- **Offer:** Priya publishes a fresh listing (as in the money tests). Marcus tabs to "Make an offer"; focus moves to the amount field, Cancel returns it to the button, and after "Send offer" focus lands on the offer summary.
- **Counter dialog and accept:** focus moves into the dialog, Tab and Shift+Tab stay inside, Escape closes it and focus returns to "Counter". Accept moves focus to the handover contract, Cancel returns it to Accept, and the seller signs and accepts with the keyboard.
- **Deal room:** the agreement texts are focusable named regions; Marcus signs every agreement with the keyboard, and focus moves to that agreement's "Signed by you" status each time.
- **Studio checklist:** on a fresh draft, the progress bar has a value, each step's button is described by its step and reports `aria-expanded`, and every step's action can be reached with Tab.

Every Tab stop on the way must draw a focus indicator (an outline or ring). The listing and the draft are deleted afterwards through `fixtures/db.ts`. It fails on serious and critical violations only; moderate and minor ones are not checked. No rules are disabled. Signed-in pages use one login, because the login rate limit (per email and IP) blocks repeated runs for several minutes. This is an automated check and does not replace a screen reader and keyboard pass.

The admin portal is scanned too (every section in the admin menu, plus the first person and listing detail pages). Demo users stay without two-factor because the money tests sign in as them, so the scan uses its own account, `a11y-admin@productexit.invalid` (`e2e/fixtures/admin.ts`). On the first run it signs that account up. On every run it makes the account an admin in the dev database, deletes its two-factor rows, and enrols a fresh TOTP secret through `/me/mfa/setup` and `/me/mfa/confirm`, with codes computed in the test. That needs the same database access as the money tests (`E2E_DATABASE_URL` or `docker compose exec`), `SKIP_EMAIL_VERIFICATION=true` and no Turnstile. Each page is checked with `expect.soft`, so one run lists every failing page. Before each scan the test waits for page-transition animations to finish, because content caught mid-fade shows false contrast failures.

## Phone layout

`npx playwright test --project=mobile` (`e2e/mobile.spec.ts`) uses a 390 × 844 touch viewport against `make dev`. It covers Studio, the Studio listing page and its data room manager, the deal room, and the buyer's data room on a listing. For the last one, the seller shares a temporary folder on Formwell with Marcus (grant), uploads a CSV with a long unbroken file name, and deletes the folder at the end. The width check compares the document with the configured viewport width, not `window.innerWidth`, because on a mobile viewport overflowing content widens the layout viewport to fit it. An absolutely positioned `sr-only` cell inside a table's sideways scroller escapes it unless the scroller is `relative`.

## Onboarding panels

`npx playwright test --project=onboarding` (`e2e/onboarding.spec.ts`) against `make dev`. It signs up a new buyer and a new seller (so `SKIP_EMAIL_VERIFICATION=true`, no Turnstile, and room under the `signup_ip` limit of 5 an hour; a 429 skips the test). The buyer's checklist ticks off a saved search made through the API and stays dismissed after a reload. The seller's panel is checked with review mode, KYC and the escrow fee payer answered in the browser only (`page.route` on `/api/v1/settings`), then with the real settings, a draft (the server's readiness count), and a published listing, after which the panel hides. Platform settings are never changed. The seller part skips unless `listing_review_mode` is `off` and `publish_requires_kyc` is false. Products are deleted afterwards; the users stay.

## Manual accessibility pass (needs a person)

Automated scans miss most screen-reader and real-device problems. Before launch, and after any big UI change, someone should go through these by hand:

**Screen readers** (VoiceOver + Safari on macOS and iOS, NVDA + Firefox or Chrome on Windows, TalkBack + Chrome on Android):

- [ ] Signup: each field's label, the password hint ("At least 12 characters") and the error after a failed submit are read out. The Terms and Privacy links say they open in a new tab, or this is acceptable.
- [ ] Listing page: the heading order makes sense in the rotor or headings list. "Make an offer" moves focus to the amount field, and Cancel returns it to the button. An offer error (for example `EMAIL_NOT_VERIFIED` or buyer requirements) is announced without moving focus.
- [ ] Counter-offer and other dialogs: the title is announced on open. Tab and Shift+Tab stay inside the dialog, Escape closes it, and focus returns to the control that opened it. The terms re-acceptance dialog cannot be left with Tab.
- [ ] Deal room: the status, the agreement texts (scrollable and focusable), the signature fields and the activity log can all be reached and read. Signing and "Check status" announce what happened.
- [ ] Studio checklist: each step is read as done or to do. "Start" / "Edit" / "Sign" buttons are read with their step name and expanded or collapsed state. The progress bar value is read out. The Listing / Data room / Analytics tabs work with the arrow keys.
- [ ] Rate-limit toast: a 429 (for example from repeated logins) is announced once, politely.
- [ ] Admin portal: the queue badges ("N waiting") are read. Suspending a user and resolving a dispute can be done with the keyboard, with confirmation read out.

**Keyboard only** (no mouse, desktop Chrome and Safari):

- [ ] The first Tab on every layout (public, Studio) shows "Skip to main content", and Enter moves focus into the page.
- [ ] Every focusable element has a visible focus indicator, including the hero search, listing cards (whole-card focus ring), the message editor and the data-room viewer.
- [ ] No keyboard trap outside modals. Menus (user menu, notifications bell, site menu on small screens) open with Enter or Space and close with Escape.

**Real devices** (an iPhone at 375–390 px and a small Android phone, portrait and landscape):

- [ ] No sideways scrolling on the marketplace, a listing, Studio, the Studio listing page, the deal room and the buyer data room. Wide tables scroll inside their own box.
- [ ] Data room viewer: PDFs and images open and can be zoomed. CSV/text previews scroll. Download works on iOS Safari (blob download).
- [ ] Text zoom at 200% (iOS Larger Text, Android font scale) does not hide controls or cut text off.
- [ ] Touch targets in the Studio nav strip, the data-room file rows and the offer panel are easy to hit (about 44 × 44 px).
- [ ] With "Reduce motion" on, page transitions and toasts do not animate.
