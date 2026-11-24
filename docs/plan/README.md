# Sellbility roadmap: user stories

These stories come from a feature audit that compared Sellbility with Flippa, Acquire.com and other marketplaces for buying and selling software. Each file is one **epic**. Each epic holds user stories with acceptance criteria and implementation notes tied to this codebase.

Read `AGENTS.md` and `docs/TECH_STACK.md` first. Every story assumes its conventions: handler → service → repo layers, `*apierr.Error`, money in cents, a new migration per schema change, an OpenAPI update, Zod-parsed responses, and feature code in `src/features/<domain>/`.

## Priority

| P | Meaning |
|---|---------|
| **P0** | Launch blocker. The product is unsafe, unusable or legally exposed without it. |
| **P1** | Buyers and sellers expect it from a competitor to Flippa or Acquire. Build it right after launch. |
| **P2** | Revenue. Sellbility currently earns only the Escrow.com broker fee. |
| **P3** | Hardening and growth. Schedule when capacity allows. |

## Epics

| # | Epic | P | Size | Depends on |
|---|------|---|------|------------|
| 02 | Email verification (shipped) | P0 | S | — |
| 03 | Transactional notifications (shipped) | P0 | M | 02 |
| 04 | [Rate limiting and abuse protection](04-rate-limiting.md) | P0 | S | — |
| 05 | [Admin: listing moderation](05-admin-listing-moderation.md) | P0 | M | 03 |
| 06 | [Admin: disputes and message reports](06-admin-disputes-and-reports.md) | P0 | M | 03 |
| 07 | [SEO and link previews](07-seo.md) | P0 | M | — |
| 08 | [Legal pages and consent](08-legal-pages.md) | P0 | S | — |
| 09 | [Watchlist and saved-search alerts](09-watchlist-and-alerts.md) | P1 | M | 03 |
| 10 | Counter-offers (shipped) | P1 | M | 03 |
| 11 | Buyer profiles and proof of funds (shipped) | P1 | M | — |
| 12 | [Letter of intent and exclusivity](12-loi-and-exclusivity.md) | P1 | L | 10 |
| 13 | [Due-diligence data room](13-data-room.md) | P1 | L | 12 |
| 14 | [Verified revenue: Stripe connector](14-stripe-revenue-connector.md) | P1 | L | — |
| 15 | [Expanded SaaS metrics](15-saas-metrics.md) | P1 | M | 14 |
| 16 | [Valuation tool](16-valuation-tool.md) | P1 | M | 15 |
| 17 | [Seller listing analytics](17-seller-analytics.md) | P1 | M | 09 |
| 18 | [Reviews and track record](18-reviews-and-track-record.md) | P1 | M | — |
| 19 | [GitHub integration](19-github-integration.md) | P1 | M | — |
| 20 | [Platform billing foundation](20-billing-foundation.md) | P2 | M | — |
| 21 | [Listing plans and featured listings](21-listing-plans-and-featured.md) | P2 | M | 20 |
| 22 | [Buyer membership](22-buyer-membership.md) | P2 | M | 20, 09 |
| 23 | [Paid add-ons](23-paid-add-ons.md) | P2 | M | 20, 16 |
| 24 | [Referral program](24-referral-program.md) | P2 | M | 20 |
| 25 | [Two-factor authentication](25-two-factor-auth.md) | P3 | M | — |
| 26 | [Account deletion and data export](26-account-deletion-and-export.md) | P3 | M | — |
| 27 | [Security headers](27-security-headers.md) | P3 | S | — |
| 28 | [Deal structures](28-deal-structures.md) | P3 | L | 12 |
| 29 | [Sold listings and content pages](29-sold-listings-and-content.md) | P3 | M | 07 |
| 30 | [Multi-currency and tax](30-multi-currency-and-tax.md) | P3 | L | 20 |
| 31 | [Growth: digest, matchmaking, public API](31-growth-digest-matching-api.md) | P3 | L | 09, 11 |

Sizes: **S** ≈ under a week, **M** ≈ 1–2 weeks, **L** ≈ 2–4 weeks, for one full-stack engineer.

## Story format

Each epic file contains:

- **Goal**: the outcome in one or two sentences.
- **Current state**: what exists today, with file references.
- **Stories**, each with:
  - an ID (`<epic>.<n>`, e.g. `03.2`)
  - *As a … I want … so that …*
  - **Acceptance criteria**: testable statements. Write a test for each where practical.
  - **Notes**: tables, endpoints, files and pitfalls.
- **Out of scope**: what this epic does not cover, so the scope stays fixed.

## Definition of done (every story)

- Migration added (never edit an applied one), and seed data updated in `server/seeds/` if demo data should show the feature.
- `server/api/openapi.yaml` updated, then `npm run openapi:types` run.
- Go: service and repo tests (integration tests clean up the rows they insert); `go test -short ./...` and `golangci-lint run ./...` pass.
- Web: Zod schema for every new response; `npm run typecheck`, `npm run lint` and `npm test` pass.
- New emails are added as `emailtpl.Def` entries, so admins can edit them.
- New secrets go through `integrations.Defs` and `Settings.Get`. New toggles and rates go in `platform_settings`.
- Marketplace-facing content respects the NDA mask (`listingNameSQL`, `ndaHidesSQL`, `MaskDetail`/`MaskSummary`).
- Resources that only parties may see return **404**, not 403, to anyone else.
- `AGENTS.md` gets a Gotchas entry if the feature has a non-obvious rule.
