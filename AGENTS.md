# AGENTS.md

Notes for AI agents and developers working in this repo. Architecture lives in `docs/TECH_STACK.md`.

## Commands

| Task | Command | CWD |
|------|---------|-----|
| Full stack (Docker, hot reload) | `make dev` | repo root |
| Postgres only | `make db` | repo root |
| Demo data | Loaded by `make dev` automatically; `make seed` force re-applies (refuses `APP_ENV=production`) | repo root |
| Go build | `go build ./...` | `server/` |
| Go test (unit only) | `go test -short ./...` | `server/` |
| Go test (with DB) | `make test-server` (needs `make db`) | repo root |
| Go lint | `golangci-lint run ./...` | `server/` |
| Web dev | `npm run dev` | `clients/web/` |
| Web typecheck / lint / test | `npm run typecheck` / `npm run lint` / `npm test` | `clients/web/` |
| Regenerate API types | `npm run openapi:types` | `clients/web/` |

## Conventions

- **Backend layers:** `httpserver` (HTTP only) → `service` (rules, transactions) → `repos` (SQL) → `models`. Handlers never run SQL.
- **Errors:** return `*apierr.Error` for expected failures. Anything else becomes a generic 500 and is logged.
- **Auth:** protect routes with the `RequireAuth` middleware on a chi group. Do not check auth by hand in handlers.
- **Money:** `BIGINT` cents plus a currency code. Never use floats. On the web, use `formatMoney`.
- **Migrations:** add a new `server/migrations/NNN_name.sql`. Never edit an applied one (checksums are enforced).
- **API contract:** update `server/api/openapi.yaml` with every endpoint change, then run `npm run openapi:types`. CI fails on drift.
- **Web:** use TanStack Query for server state, Zod-parse every response (`apiFetch(path, schema)`), and keep feature code in `src/features/<domain>/`.
- **TypeScript:** use exhaustive `switch` with a `never` default on status unions. Keep imports at the top of the file.
- **Secrets** go in env vars. **Product toggles and fee rates** go in the `platform_settings` table.

## Gotchas

- The access token is kept in memory only. The refresh token is an httpOnly cookie scoped to `/api/v1/auth`. The SPA calls the API same-origin (Vite proxy in dev, nginx in prod), so set `VITE_API_URL` only if you deliberately go cross-origin.
- Refresh tokens rotate on every use. Replaying an old one revokes all of the user's sessions.
- Version pins: TypeScript is pinned to `~6.0` (typescript-eslint does not support 7 yet), and ESLint to `^9` (eslint-plugin-jsx-a11y does not support 10 yet). `openapi-typescript` runs through `npx` because its peer dependency is TS 5.
- Go integration tests skip unless `TEST_DATABASE_URL` is set. `make test-server` points them at the dev database, so tests that insert visible data (listings) must delete it in `t.Cleanup`.
- Marketplace routes (`/api/v1/listings*`, `/api/v1/settings`) are public on purpose: browsing needs no account. Only expose published listings from them (the detail page also shows `under_offer`), and never seller contact details. `GET /listings/{id}` uses `OptionalAuth` to add the visitor's own offer/deal state.
- Seed data lives in `server/seeds/`, never in migrations (those hold schema and platform settings only). With `SEED_DEMO_DATA=true` (set in `docker-compose.dev.yml` and `.env.example`) the API applies it at startup, but only when `dev.sql` changed since the last run (its hash is stored in `platform_settings.dev_seed_version`), so hot reloads don't reset test deals. Demo logins: priya@ / marcus@sellbility.invalid, password `DEMO_PASSWORD` (default `sellbility-demo`).
- `make dev` uses `--renew-anon-volumes` because the web container's `node_modules` is an anonymous volume. Without it, newly added npm packages never reach the container and Vite fails to resolve them.
- Deal rooms and Studio products return **404, not 403**, to non-parties and non-owners, so IDs don't reveal what exists.
- The listing-readiness checklist is derived on the server (`service.Readiness`) from stored state, and `Publish` re-checks it. Never let the client mark a step done.
- Integrations (GitHub, Stripe/Paddle revenue, Plausible), escrow funding and agreement PDFs are not built. The UI shows them as "Soon" or disabled. Domain ownership is a DNS TXT check: `POST /studio/products/{id}/domain` issues a record at `_sellbility.<domain>`, and `POST .../domain/check` marks it passed only when that TXT value is published. The token lives in `domain_challenges` and is not stored on the verification row. A domain can be verified on only one product. Integration tests insert other sources, verifications and `funded_at` directly to stand in for the integrations that aren't built.
- Auctions close in a goroutine started by `app.Run` (`AuctionService.RunCloser`). It runs in every API instance; `SKIP LOCKED` keeps two instances from closing the same auction. Never expose `reserve_price_cents` outside the seller's Studio endpoints.
- Identity verification uses Stripe Identity's hosted flow (`STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`; webhook at `/api/v1/webhooks/stripe`). A verified session sets `kyc_status = verified`, which is the identity badge next to the name. Store only the session id: Stripe's session `url` is a single-use credential, so never persist or log it. Verified outputs (name, DOB, ID number) are never read. `verified` is sticky because webhooks can arrive out of order. `POST /me/identity-verification/refresh` re-reads the session when the user returns, so the flow works without webhooks in dev. With no secret key, starting a verification returns 503. Unsigned webhooks are accepted only when `APP_ENV` is not `production`.
- `publish_requires_kyc` in `platform_settings` is off by default; turn it on to require `kyc_status = verified` (Stripe Identity) before listing.
- Checkr background checks use the hosted invitation (`CHECKR_API_KEY`, `CHECKR_PACKAGE`, `CHECKR_WEBHOOK_SECRET`). The API never collects a Social Security number. A report result of `clear` sets `background_check_status = clear`, which is the green check on the profile. With no API key, starting a check returns 503. Unsigned webhooks are accepted only when `APP_ENV` is not `production`.
- Studio has no separate "Products" page. `/studio` is a **listings table** (stats and past listings sit with it). A row opens `/studio/listings/:productId` for the readiness checklist, pricing, sources, and offers. `/studio/listings` with no id redirects to `/studio`, and `/studio?product=` redirects to that listing page. "New Listing" is `/studio/listings/new` and can pre-fill from a website through `POST /studio/products/autofill` (`internal/siteinfo`). That fetches server-side, so it dials only public IPs on ports 80/443, checked after DNS and on every redirect. Keep that guard; `siteinfo.Options{AllowPrivate: true}` is for tests only.
- Live listings can be edited. `lockOwnedContent` (service/studio.go) lets a **published** listing's name, tagline, description, category, billing model, tech stack, website, sale reason, inclusions, services, stats and logo change, but not its stage, price, format, auction settings or signed handover terms (`lockOwnedEditable` still guards those, and the domain check). Both locks refuse `under_offer` and `ended`, and `StudioProduct.contentEditable` reports it to the UI. The stats boxes come from `PUT /studio/products/{id}/stats`: revenue fields go in a self-reported `product_metrics` row for the current month (a connector row for the same month wins), traction goes in `traction_signals`, and `products.monthly_costs_cents` overrides the account-inventory total only when it differs from it. Logos are stored beside profile photos (`AVATAR_DIR`, `logo-<productId>.<ext>`) and served publicly at `/api/v1/logos/{productId}`, like avatars.
- Messaging is listing inquiries (`conversations`, `conversation_messages`, `message_attachments`, likes, reports; migration 012), separate from the deal-room `messages` log. A buyer has one thread per listing and the seller replies in it. Bodies are markdown (4,000 chars) and the SPA renders them with `react-markdown` (no raw HTML, no images, links `noopener nofollow`). The editor (`features/messages/rich-editor.tsx`) is WYSIWYG and serializes to markdown. Attachments (5 per message, 10 MB each) live in Postgres, and their type is sniffed from the bytes. Only images and PDFs are served inline, everything else downloads, and the route needs the bearer token, so the SPA fetches them as blobs. Non-parties get 404. The unread badge polls `GET /me/conversations/unread`. Reports are stored (`message_reports`, status `open`) but there is no admin review screen yet, and no email notification (`notify_*` flags don't cover messages).
