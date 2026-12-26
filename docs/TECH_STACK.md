# Product Exit — Architecture & Stack Blueprint

This is the reference for how Product Exit is built: a **monorepo** with a **Go API**, a **React SPA**, and **PostgreSQL**, set up for local Docker development and straightforward deployment.

---

## 1. What Product Exit Is

**Product Exit** is a marketplace where software engineers **build products, grow them to pre-revenue or post-revenue, and sell them**. Buyers find listings, review verified metrics, make offers, pay through escrow, and receive a **guided handover** of every asset (code, domains, infrastructure, accounts, customers).

### Core flows

| Flow | Description |
|------|-------------|
| **Build** | Sellers create a *product* profile: description, tech stack, stage, and optional connected data sources (Stripe, analytics) for verified metrics. |
| **List** | Sellers publish a *listing* with an asking price. The public teaser is anonymized; full details sit in a **data room** behind an NDA. |
| **Discover** | Buyers browse and filter listings by stage (`pre_revenue` / `post_revenue`), price, MRR, category, and stack. |
| **Offer** | Buyers sign the NDA, request data-room access, ask questions, and submit offers (amount, terms, inspection period). Sellers accept, counter, or decline. |
| **Escrow** | When an offer is accepted, a *deal* is created. The buyer funds escrow; the funds are held until handover is confirmed. |
| **Handover** | A checklist of transferable assets (GitHub repo, domain, hosting, payment processor, email list, social accounts, docs). The seller marks each one transferred and the buyer confirms it. |
| **Close** | When the buyer confirms (or the inspection period ends with no dispute), escrow releases funds to the seller minus the platform fee. |

### Business model

- **Success fee** on closed deals (a percentage of the sale price, taken at escrow release).
- Optional paid listing upgrades later (featured placement, valuation reports).

---

## 2. Monorepo Layout

```
productexit/
├── server/                   # Go API (module: github.com/productexit/productexit/server)
│   ├── cmd/
│   │   └── server/           # Main HTTP entry point
│   ├── api/
│   │   └── openapi.yaml      # API contract (source of truth for TS types)
│   ├── migrations/           # Numbered SQL (001_*.sql, 002_*.sql, …), embedded
│   ├── internal/
│   │   ├── app/              # Wiring: config, DB, migrations, HTTP server
│   │   ├── config/           # Env-based config
│   │   ├── db/               # pgx pool
│   │   ├── migrate/          # Embedded migration runner
│   │   ├── httpserver/       # Chi router, middleware, handlers (one file per domain)
│   │   ├── service/          # Business logic (auth, listings, offers, deals, handover)
│   │   ├── repos/            # pgx data access
│   │   ├── models/           # Domain types and constants
│   │   ├── auth/             # JWT, Argon2id passwords, refresh tokens
│   │   ├── apierr/           # JSON error envelope
│   │   ├── escrowcom/        # Escrow.com API client (deal funding; Product Exit is the broker)
│   │   ├── integrations/     # Revenue/analytics verification connectors (planned)
│   │   └── jobs/             # Postgres-backed job queue + workers (planned)
│   ├── Dockerfile
│   └── .env.example
├── clients/
│   └── web/                  # React SPA (Vite + TS + Tailwind v4); Playwright in e2e/
├── docs/                     # TECH_STACK.md, ADRs, domain docs
├── docker-compose.yml        # Base: postgres, server, web
├── docker-compose.dev.yml    # Dev overlay: Vite HMR :5173, Go live reload
├── docker-compose.prod.yml   # Production overlay (APP_ENV=production): nginx static web :3000
├── docker-compose.smoke.yml  # Prod images with dev settings, for the CSP smoke test
├── Makefile                  # Common dev commands
├── AGENTS.md                 # Commands, env vars, and gotchas for agents/devs
└── .github/workflows/ci.yml  # CI
```

**Pattern:** one repo, several deployable artifacts. The API and the SPA are versioned together, and the API contract lives in `server/api/openapi.yaml`.

---

## 3. Tech Stack

| Layer | Choices |
|--------|---------|
| **API** | Go **1.26**, [chi v5](https://github.com/go-chi/chi), [pgx v5](https://github.com/jackc/pgx), `log/slog` (JSON logs) |
| **Auth** | Short-lived JWT access tokens (`golang-jwt/jwt/v5`), rotating refresh tokens in an httpOnly cookie, Argon2id passwords; TOTP/WebAuthn MFA before money moves |
| **DB** | PostgreSQL **16** |
| **Payments / escrow** | **Escrow.com** (Product Exit as broker; the success fee is a `broker_fee` item). Parties agree, pay and accept on Escrow.com; Product Exit mirrors the state by webhook, sync and refresh. Stripe Connect may follow for small deals. |
| **Identity / KYC** | Stripe Identity (or the Connect onboarding KYC) required before listing or funding a deal |
| **Metric verification** | Read-only API key connectors: Stripe, Paddle, Lemon Squeezy, Dodo Payments (revenue); Plausible / Google Analytics (traffic) |
| **File storage** | S3-compatible (MinIO locally, S3/R2 in prod) for data-room documents |
| **Email** | Transactional provider (Postmark/Resend) behind an interface; Mailpit locally |
| **Web app** | React **19**, Vite **8**, TypeScript **6.0**, Tailwind CSS **v4** (`@tailwindcss/vite`) |
| **Routing (web)** | React Router **v8** (declarative `BrowserRouter` + `Routes`, imported from `react-router`) |
| **Server state (web)** | **TanStack Query** from day one |
| **Validation (web)** | Zod schemas for API responses and forms |
| **API types (web)** | `openapi-typescript` (run via `npx`) generated from `server/api/openapi.yaml` into `src/lib/generated/` |
| **Tests (web)** | Vitest **5**, Testing Library, MSW **3** |
| **Tests (API)** | `go test` with a Postgres service in CI |
| **E2E** | Playwright in `clients/web/e2e` (CSP smoke in CI; money flows local) |
| **Containers** | Docker Compose (base + dev/prod overlays) |
| **Lint (web)** | ESLint **9** (pinned until `eslint-plugin-jsx-a11y` supports 10), typescript-eslint, jsx-a11y, react-hooks |
| **CI** | GitHub Actions: golangci-lint, go test, govulncheck, web lint/typecheck/OpenAPI drift/test/build |

**Local ports:**

| Service | Port |
|---------|------|
| Web (Vite) | `5173` |
| API | `8080` |
| Postgres | `5432` (user/pass/db: `productexit` / `productexit` / `productexit`) |
| MinIO (when added) | `9000` (API), `9001` (console) |
| Mailpit (when added) | `8025` (UI), `1025` (SMTP) |

---

## 4. Domain Model

The core aggregates, roughly in the order they appear in a deal:

| Aggregate | Key fields | Notes |
|-----------|-----------|-------|
| **users** | email, password_hash, display_name, kyc_status, mfa | A single user can be both buyer and seller. |
| **products** | owner_id, name, tagline, description, category, tech_stack[], stage, website_url | What the seller built; it exists before and independently of a listing. |
| **product_metrics** | product_id, period, mrr_cents, revenue_cents, active_users, source (`self_reported` / `verified:stripe` …) | Time series. Verified rows come from connectors and display a badge. |
| **listings** | product_id, status, listing_type, asking_price_cents, currency, published_at; auctions add reserve_price_cents, auction_days, ends_at, current_bid_cents, bid_count, high_bidder_id | Statuses: `draft → published → under_offer → sold` (or `withdrawn`); auctions can also end as `ended` (no sale). `asking_price_cents` is the fixed price or the auction's starting bid. |
| **bids** | listing_id, bidder_id, amount_cents | Strictly increasing, placed under a row lock on the listing. A deal comes from an accepted offer **or** a winning bid (`deals.offer_id` / `deals.bid_id`, exactly one). |
| **ndas** / **data_room_access** | listing_id, buyer_id, signed_at, granted_at | Data-room access is gated on a signed NDA plus seller approval. |
| **offers** | listing_id, buyer_id, amount_cents, terms, inspection_days, status, parent_offer_id | Counter-offers link through `parent_offer_id`. |
| **deals** | listing_id, offer_id, buyer_id, seller_id, amount_cents, fee_cents, status | A state machine (see below). Every transition is written to `deal_events`. |
| **escrow_transactions** | deal_id, provider, provider_ref, reference, status (`pending` / `funded` / `released` / `refunded` / `cancelled`), amount_cents, fee_cents, buyer_agreed, seller_agreed | One Escrow.com transaction per funding attempt; at most one that isn't cancelled per deal. Mirrors the provider and is never the source of truth for funds. |
| **handover_items** | deal_id, kind (`github_repo`, `domain`, `hosting`, `stripe_account`, `email_list`, `social`, `docs`, `other`), seller_marked_at, buyer_confirmed_at | Generated from a template plus custom items. |
| **messages** | deal_id or listing_id, sender_id, body | Buyer/seller conversation, kept for dispute evidence. |
| **audit_log** | actor_id, action, entity, entity_id, data | Append-only. Required for anything that touches money. |

### Deal state machine

```
offer accepted (deal opens; other open offers declined; listing → under_offer)
   → awaiting_signatures     (both parties sign the asset purchase, IP assignment, transition services, and non-compete and post-sale support agreements)
   → awaiting_funding        (buyer pays into escrow)
   → handover_in_progress    (provider confirms funding; seller marks assets sent, buyer confirms each)
   → inspection              (last item confirmed; inspection clock starts — undoing a confirmation reopens handover)
   → completed               (funds released to seller, fee captured)

Any active status → disputed (raise an issue; pauses handover and escrow; status_before_dispute is kept)
disputed → (resolved → previous status | completed | refunded)
awaiting_signatures / awaiting_funding → cancelled (timeout or mutual)
```

Rules:

- Transitions happen **only** in `service/deals`, inside a transaction, guarded by `SELECT … FOR UPDATE` on the deal row. Each one is written to `deal_events`; money-relevant ones also go to `audit_log`.
- **Listing formats.** *Fixed price* takes offers (and "buy at asking price", which is an offer at the asking price). *Auction* takes bids only. Each bid must beat the current one by the larger of $100 or 2% (`platform_settings.auction_rules`). A bid in the last 10 minutes extends the end by 10 minutes. When time is up, a background loop in the API (every 30 s, `FOR UPDATE SKIP LOCKED`, one transaction per auction) opens a deal with the highest bidder if the minimum price was met. Otherwise the listing becomes `ended` and the seller can accept the high bid or relist. Buyers only see whether the minimum was met, never its amount.
- **Handover contract.** Support days and non-compete months are a contract. The seller signs it in Studio (typed name) before the listing can publish. Accepting an offer, or an ended auction's high bid, freezes that text onto the deal and records the seller's signature. The buyer signs it in the deal room. An auction the closer settles on its own leaves the seller to sign there too. Escrow stays blocked until both have signed every agreement.
- **Executed copies.** Once everyone required has signed an agreement, letter of intent, amendment, seller note, earnout or NDA, a background loop makes each party a PDF (signed text, signature page, audit certificate), stores it in blob storage and emails it. Each party can download only their own copy, from the deal room, the NDA screens or Settings.
- **Built so far:** offers, acceptance, signatures, Escrow.com funding and release, handover, inspection start and disputes. **Not built yet:** dispute resolution (Escrow.com runs its own dispute process for the money) and pushing handover progress to Escrow.com (ship/receive need Escrow.com partner approval and the `As-Customer` header, so parties click them on Escrow.com). Release comes from Escrow.com: the buyer accepts there, or its inspection period lapses.
- Money amounts are **integer minor units** (`BIGINT` cents) plus an ISO currency code. Never use floats.
- Payment-provider webhooks are verified, stored raw, and processed **idempotently** through the job queue.

---

## 5. Backend Architecture

### 5.1 Four-layer split

1. **`httpserver`** — HTTP only: decode JSON, validate, call services, write JSON or errors. One file per domain (`auth.go`, `listings.go`, `deals.go`, …). The router lives in `server.go`.
2. **`service`** — Business rules, state transitions, orchestration, transactions.
3. **`repos`** — SQL via pgx, one file per aggregate.
4. **`models`** — Structs and domain constants.

**Entry flow:**

```
cmd/server/main.go
  → app.Run(ctx, migrations.FS)
    → config.Load()
    → db.NewPool(DATABASE_URL)
    → migrate.Run (if RUN_MIGRATIONS=true)
    → build repos → services
    → httpserver.NewHandler(Deps) on http.Server (graceful shutdown)
```

### 5.2 HTTP conventions

- **API prefix:** `/api/v1/...`
- **Health:** `GET /health` (liveness), `GET /health/ready` (DB ping)
- **Contract:** `GET /api/openapi.yaml` serves `server/api/openapi.yaml`
- **Errors:** a stable JSON envelope from `apierr`:

  ```json
  { "error": { "code": "FORBIDDEN", "message": "Human-readable text." } }
  ```

- **Middleware (chi):** RequestID, structured access log, Recoverer, CORS (`PUBLIC_WEB_ORIGIN`), and **`RequireAuth`** applied to route groups (no per-handler manual checks). Client IPs come from a trusted-proxy allowlist, not chi's deprecated `RealIP`, which is spoofable.
- **404 / 405:** explicit JSON handlers

### 5.3 Auth & authorization

- **Signup/login:** Argon2id hash. The response includes a short-lived access JWT (15 min, claims: `sub`, `email`, `jti`) and sets a rotating **refresh token** as an httpOnly, `SameSite=Lax` cookie. Refresh tokens are stored hashed in the DB. The just-rotated token is accepted again for 30 s (same successor), so concurrent tabs and retries don't end the session; any older replay revokes every session.
- **Access token on the client:** held **in memory** and re-obtained on page load via `POST /api/v1/auth/refresh`. It is never written to `localStorage`, because this app moves money.
- **Authorization:** ownership-based and checked in services ("only the listing owner can edit", "only deal parties can read deal messages"). A small platform-role set (`admin`, `support`) handles dispute resolution and moderation.
- **Step-up:** MFA plus completed KYC are required to publish a listing, fund escrow, or release funds.

### 5.4 Configuration

- **Secrets & infra** come from env vars (`server/.env`, based on `.env.example`):
  - `DATABASE_URL`, `JWT_SECRET` (≥32 chars), `PORT`, `PUBLIC_WEB_ORIGIN`, `RUN_MIGRATIONS`, `COOKIE_SECURE`
  - Later: `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `S3_*`, `EMAIL_*`
- **Product toggles and fee rates** are stored in the DB (`platform_settings`), not in build-time `VITE_*` flags. The web app reads them at runtime.

### 5.5 Migrations

- Sequential SQL files in `server/migrations/`, embedded with `embed.FS`, and applied on startup when `RUN_MIGRATIONS=true`.
- Tracked in `schema_migrations` (version + checksum), and serialized with a Postgres advisory lock so multiple instances can start safely.
- Migrations are forward-only. Fix mistakes with a new migration, not by editing an applied one.

### 5.6 Background work

- A **Postgres job queue** (`jobs` table, `FOR UPDATE SKIP LOCKED`) for webhook processing, metric syncs, inspection-period timers, escrow timeouts, and emails.
- Workers run in the same binary (behind the `WORKERS_ENABLED` flag) and can be split out later.

---

## 6. Frontend Architecture

### 6.1 Bootstrap (`clients/web/src/main.tsx`)

```
StrictMode
  QueryClientProvider
    BrowserRouter
      AuthProvider
        App
```

### 6.2 Structure

```
src/
├── app.tsx               # Routes
├── main.tsx              # Providers
├── lib/
│   ├── api.ts            # apiBaseUrl, apiFetch (auth header, refresh-on-401, error parsing)
│   ├── schemas.ts        # Zod schemas for API payloads
│   └── generated/        # openapi-typescript output
├── features/             # One folder per domain: auth/, listings/, offers/, deals/
├── pages/                # Route-level pages
│   └── <feature>/        # api.ts (query/mutation hooks), components, pages
├── components/           # Shared UI primitives
└── test/                 # Vitest setup, MSW handlers
```

### 6.3 Key routes

| Route | Purpose |
|-------|---------|
| `/` | Public marketplace: hero + filterable listings (filters live in the URL; no account needed) |
| `/listings/:id` | Listing teaser; the data room is unlocked after NDA (`/listings` redirects to `/`) |
| `/studio` | Seller Studio listings table. `/studio/listings/:productId` is one listing (readiness, pricing, sources, offers). `/studio/listings/new` starts one. |
| `/deals` | My deals: deals as buyer or seller, plus offers you've made |
| `/deals/:id` | Deal room: status timeline, escrow, agreements, handover checklist, activity and messages (parties only) |
| `/login`, `/signup` | Auth |

### 6.4 Conventions

- TanStack Query for all server state, with query keys defined per feature.
- Zod-parse every API response at the boundary.
- Format money from integer cents with `Intl.NumberFormat`, and never do float arithmetic on prices.
- Use exhaustive `switch` with a `never` default for status enums (deal status, listing status).
- Keep all imports at the top of the file.

---

## 7. Local Development

```bash
# Full stack in Docker with hot reload
make dev            # docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
# Web: http://localhost:5173   API: http://localhost:8080
```

Without running the app in Docker:

```bash
make db             # start postgres only
cp server/.env.example server/.env
make server         # cd server && go run ./cmd/server
make web            # cd clients/web && npm install && npm run dev
```

Production images with demo data (what the CSP smoke test runs):

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml -f docker-compose.smoke.yml up --build
# Web (nginx): http://localhost:3000   API: http://localhost:8080
```

Production (`APP_ENV=production`; the required variables are listed at the top of `docker-compose.prod.yml`, and the API refuses to start on unsafe configuration):

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up --build -d
# Web (nginx): :3000, behind your TLS terminator. The API and Postgres publish no ports.
```

The hosted deployment (staging and production) runs on one DigitalOcean droplet each, with Docker Compose behind Caddy, and is described in [DEPLOYMENT.md](DEPLOYMENT.md).

---

## 8. CI & Quality Gates

`.github/workflows/ci.yml` runs on PRs to `main`, which must pass it and be up to
date with `main` to merge. A merge is not tested again, except when the commit
didn't come from a tested PR (`docs/DEPLOYMENT.md`, "Everyday deploys"). On `main`
it otherwise runs only to refresh caches (dependency changes, and weekly):

| Job | What it does |
|-----|--------------|
| **service-tests** (4 shards) | `internal/service` tests with `-race`, split by `scripts/ci/test-shard.sh`, each shard with its own Postgres 16 |
| **server** | Postgres 16 service, `go vet`, golangci-lint, every other package's tests with `-race`, govulncheck, build, script tests |
| **web** | `npm ci`, ESLint, `tsc -b`, OpenAPI types check, Vitest |
| **lighthouse** | `vite build`, then Lighthouse (SEO 95 or above) |
| **csp-smoke** | Playwright CSP smoke (`npm run test:e2e` in `clients/web`). Money flows are `npm run test:e2e:money` and are not in CI. |
| **CI passed** | Fails unless every job above passed. The one check the `main` ruleset requires; a new job must be added to its `needs`. |

| Task | Command | CWD |
|------|---------|-----|
| Go build | `go build -o bin/server ./cmd/server` | `server/` |
| Go test | `go test ./...` | `server/` |
| Go lint | `golangci-lint run ./...` | `server/` |
| Web typecheck | `npm run typecheck` | `clients/web/` |
| Web test | `npm test` | `clients/web/` |
| Web lint | `npm run lint` | `clients/web/` |

---

## 9. Trust, Safety & Compliance

A marketplace that holds money and transfers businesses needs these from early on:

| Concern | Approach |
|---------|----------|
| **Money movement** | Never hold funds directly. Use a licensed provider (Stripe Connect / Escrow.com). Write every movement to `escrow_transactions` and `audit_log`. |
| **KYC / AML** | Identity verification for sellers before publishing and for buyers before funding. Payouts go only to verified Connect accounts. |
| **Confidentiality** | NDA click-through with a stored signature record, per-buyer data-room access, signed S3 URLs, and access logs. |
| **Metric fraud** | Prefer verified connectors. Label self-reported numbers clearly. Run anomaly checks on sudden metric jumps before publishing. |
| **Disputes** | Inspection period, evidence from messages and handover timestamps, and admin resolution tooling. |
| **Privacy** | GDPR/CCPA data export and deletion (deals and audit logs kept as legal records). |
| **Security** | Rate-limit auth endpoints, add MFA, keep dependencies current (govulncheck, Dependabot), and set CSP headers on the web app. |

---

## 10. Build Roadmap

### Phase 0 — Platform skeleton (this repo, now)

- [x] Monorepo layout, Docker Compose, Makefile, CI
- [x] Go API: config, pgx pool, embedded migrations, chi router, JSON errors, health checks
- [x] Auth: signup, login, refresh (rotating cookie), logout, `GET /api/v1/me`, `RequireAuth` middleware
- [x] Web: Vite + React + TS + Tailwind v4, React Router, TanStack Query, Zod, login/signup, protected dashboard

### Phase 1 — Listings

- Products, listings (CRUD + publish), self-reported metrics, public browse/search, listing detail

### Phase 2 — Offers & data room

- NDA + data-room access requests, S3 file storage, offers/counter-offers, messaging, email notifications

### Phase 3 — Deals & escrow

- Deal state machine, Stripe Connect onboarding + KYC, escrow fund/release/refund, webhooks via the job queue, platform fee

### Phase 4 — Handover & close

- Handover checklist templates, seller/buyer confirmations, inspection timer, disputes, admin console

### Phase 5 — Trust & growth

- Verified revenue/traffic connectors, valuation estimates, featured listings, saved searches/alerts, MFA everywhere, Playwright CSP smoke on PRs (money-flow E2E is local)

---

## 11. Starter Dependencies

**Go (`server/go.mod`):**

```
github.com/go-chi/chi/v5
github.com/go-chi/cors
github.com/jackc/pgx/v5
github.com/golang-jwt/jwt/v5
github.com/alexedwards/argon2id
github.com/google/uuid
```

**Web (`clients/web/package.json`):**

```
react, react-dom, react-router, @tanstack/react-query, zod
vite, @vitejs/plugin-react, typescript@~6.0, tailwindcss, @tailwindcss/vite
vitest, @testing-library/react, @testing-library/jest-dom, jsdom, msw
eslint@^9, typescript-eslint, eslint-plugin-jsx-a11y, eslint-plugin-react-hooks
```

---

## 12. One-Paragraph Summary

**Product Exit** is a **monorepo marketplace** for buying and selling software products. It runs as a **stateless Go API** (chi + pgx + JWT, layered `httpserver → service → repos → models`) and a **React 19 SPA** (Vite + TS + Tailwind v4 + TanStack Query + Zod), backed by **PostgreSQL 16** and run with **Docker Compose**. Its core is a **listing → offer → escrow-backed deal → guided handover** pipeline. Money is stored as integer cents and moved only through a licensed provider (Stripe Connect first). Every deal transition is transactional and audited. Secrets live in env vars and product toggles in the database. The platform patterns that mature projects add late (an OpenAPI contract, auth middleware, server-state caching, a Postgres job queue) are adopted **from day one**.
