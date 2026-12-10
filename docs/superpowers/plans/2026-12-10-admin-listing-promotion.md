# Admin Listing Promotion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Admins can feature one listing for free (N days, until a date, until sold, until removed), which waives its success fee while active, and can end a published listing's early access.

**Architecture:** A `listing_promotions` table (one row per listing). `repos.FeaturedListingIDs` and `repos.listingFeeSQL` consult an active row; `removeListingTx` and `markReleased` close it. Admin-only endpoints under `/admin/listings/{id}` set/end it and end early access; the admin listing page and the seller's Studio feature card show it.

**Tech Stack:** Go (chi, pgx), Postgres migrations, React + TanStack Query + Zod, OpenAPI.

**Spec:** `docs/superpowers/specs/2026-12-10-admin-listing-promotion-design.md`

## Global Constraints

- Layers: handlers → `AdminService` → repos. No SQL in handlers; expected failures are `*apierr.Error`.
- Admin-only actions use `s.Authorize` (admin) in the service and sit in the `requireAdmin` route group; every change writes `audit_log`.
- Active promotion = `ended_at IS NULL AND (ends_at IS NULL OR ends_at > now())`.
- `days` 1–3650; `endsOn` is a `YYYY-MM-DD` date strictly after today (UTC); stored `ends_at` = start of the next day, UTC. `note` ≤ 500 chars.
- Promotion can't be set on `sold`, `removed`, `ended`, `withdrawn` listings (`409`).
- Fee is snapshotted at `openDeal`; never touch open deals.
- Featured strip rules unchanged: `published`, `listingPublicSQL`, category match, 6 slots, 5-minute rotation.
- No email to the seller.
- `openapi.yaml` updated with every endpoint change, then `npm run openapi:types` (in `clients/web/`).
- Web: `aria-disabled` (not `disabled`) on pending buttons; move focus when a control disappears; exhaustive `switch` with `never` default on `endRule`.
- Integration tests clean their audit rows / data in `t.Cleanup`.

## Review Focus

1. **Relisting / restore:** a removed-then-restored listing (same row) must not be featured or fee-free again → test in Task 2.
2. **Expired dated promotion:** after `ends_at` the listing leaves the strip and fee returns, with no scheduler → test in Task 1 (set `ends_at` into the past).
3. **Promotion on a draft/early-access listing:** not in the strip until published and public; fee already 0 → test in Task 1.
4. **Replacing a promotion that had ended** (re-set after End) must make it active again (upsert clears `ended_*`) → test in Task 1.
5. **Ending early access on a listing not in early access / not published** → `409`, test in Task 3.

---

### Task 1: Table, featured pool, fee, set/end service

**Files:**
- Create: `server/migrations/093_listing_promotions.sql`
- Create: `server/internal/repos/listing_promotions.go`
- Create: `server/internal/models/listing_promotion.go`
- Create: `server/internal/service/listing_promotions.go`
- Modify: `server/internal/repos/promotions.go` (`FeaturedListingIDs`)
- Modify: `server/internal/repos/offers.go:46` (`listingFeeSQL`)
- Test: `server/internal/service/listing_promotions_test.go`

**Interfaces:**
- Produces (models):
  ```go
  const (PromotionDays = "days"; PromotionDate = "date"; PromotionUntilSold = "until_sold"; PromotionUntilRemoved = "until_removed")
  type ListingPromotion struct {
      EndRule string `json:"endRule"`; EndsAt *time.Time `json:"endsAt"`; Note string `json:"note"`
      CreatedByName string `json:"createdByName"`; CreatedAt time.Time `json:"createdAt"`
      EndedAt *time.Time `json:"endedAt"`; EndReason string `json:"endReason"` // "" | admin | sold | removed
      Active bool `json:"active"`
  }
  ```
- Produces (repos):
  - `const activeListingPromotionSQL` — boolean SQL fragment for listing alias `l`: `EXISTS (SELECT 1 FROM listing_promotions lp WHERE lp.listing_id = l.id AND lp.ended_at IS NULL AND (lp.ends_at IS NULL OR lp.ends_at > now()))`
  - `UpsertListingPromotion(ctx, db DBTX, listingID, adminID uuid.UUID, rule string, endsAt *time.Time, note string) error` (ON CONFLICT replaces all fields, clears `ended_*`)
  - `EndListingPromotion(ctx, db DBTX, listingID uuid.UUID, endedBy *uuid.UUID, reason string) (bool, error)` — stamps only an active row; returns whether one was ended
  - `GetListingPromotion(ctx, db DBTX, listingID uuid.UUID) (*models.ListingPromotion, error)` — nil, nil when none
- Produces (service):
  ```go
  type SetListingPromotionInput struct {
      EndRule string `json:"endRule"`; Days int `json:"days"`; EndsOn string `json:"endsOn"`
      Note string `json:"note"`; EndEarlyAccess bool `json:"endEarlyAccess"`
  }
  func (s *AdminService) SetListingPromotion(ctx, actorID, listingID uuid.UUID, in SetListingPromotionInput) error
  func (s *AdminService) EndListingPromotion(ctx, actorID, listingID uuid.UUID) error
  ```
  `EndEarlyAccess` is accepted here but wired in Task 3.

- [ ] **Step 1: Migration 093**

  `listing_promotions`: `listing_id UUID PRIMARY KEY REFERENCES listings(id) ON DELETE CASCADE`, `end_rule TEXT NOT NULL CHECK (end_rule IN ('days','date','until_sold','until_removed'))`, `ends_at TIMESTAMPTZ` with `CHECK ((end_rule IN ('days','date')) = (ends_at IS NOT NULL))`, `note TEXT NOT NULL DEFAULT ''`, `created_by UUID NOT NULL REFERENCES users(id)`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `ended_at TIMESTAMPTZ`, `ended_by UUID REFERENCES users(id)`, `end_reason TEXT CHECK (end_reason IN ('admin','sold','removed'))`. Header comment explains the fee rule.

- [ ] **Step 2: Write failing test `TestListingPromotionFeaturesAndWaivesFee`**

  Using `newUser`, `insertPricedListing(t, pool, seller, 4_000_000, false, false)`, `endEarlyAccess`, an admin user (`platform_role = 'admin'`), and an `inStrip` helper over `repos.FeaturedListingIDs(ctx, pool, "")`. Skip if `success_fee_bps` is 0. Assert:
  - non-admin `SetListingPromotion` → error.
  - before: not in strip, `repos.CurrentListing(...).FeeBps == baseFee`.
  - `{EndRule: "until_sold"}` → in strip, fee 0; audit row `listing.promotion_set` exists.
  - `{EndRule: "days", Days: 0}` and `Days: 3651` → validation error; `{EndRule: "date", EndsOn: <today UTC>}` → validation error; `{EndRule: "bogus"}` → validation error.
  - `{EndRule: "date", EndsOn: <today+3>}` → `GetListingPromotion.EndsAt` equals that date + 1 day 00:00 UTC.
  - `UPDATE listing_promotions SET ends_at = now() - interval '1 minute'` → not in strip, fee back to baseFee (Review Focus 2).
  - `EndListingPromotion` on that already-expired row → no error; then `SetListingPromotion({EndRule:"until_removed"})` → active again (Review Focus 4); `EndListingPromotion` → not in strip, `EndReason == "admin"`, audit `listing.promotion_ended`.
  - Open a deal while active (`MakeOffer` + `Accept`, as in `TestSuccessFeeWaiver`), then end the promotion → `deal.FeeBps == 0`.
  - A second listing still in early access (no `endEarlyAccess`) with an active promotion → not in strip, fee 0 (Review Focus 3).
  - `UPDATE listings SET status='sold'` on a scratch listing → `SetListingPromotion` returns 409.
  - Cleanup: delete audit rows for these listings.

- [ ] **Step 3: Run, expect FAIL** — `make test-server` filtered: `cd server && TEST_DATABASE_URL=… go test ./internal/service -run TestListingPromotion -v` (compile failure).

- [ ] **Step 4: Implement** models, repos, service; add `OR `+activeListingPromotionSQL inside `FeaturedListingIDs`' existing OR group (applies to category strips too); in `listingFeeSQL` change the first `WHEN` to `WHEN (SELECT u.success_fee_waived …) OR `+activeListingPromotionSQL+` THEN 0`. Service locks with `repos.LockListingModeration`, returns `errAdminListingNotFound` on not-found, validates per Global Constraints, `endsAt` computed from `time.Now().UTC()` via an injectable `now` if `AdminService` has one (otherwise `time.Now`). Audit details: `{"endRule", "endsAt", "note"}`.

- [ ] **Step 5: Run, expect PASS**; also `go test -short ./...` and `go build ./...`.

- [ ] **Step 6: Commit** `Admin: feature one listing for free and waive its success fee`

### Task 2: End on sale and removal

**Files:**
- Modify: `server/internal/service/admin_listings.go` (`removeListingTx`)
- Modify: `server/internal/service/escrow.go:~560` (`markReleased`, after `SetListingStatus(... ListingSold)`)
- Test: `server/internal/service/listing_promotions_test.go`

**Interfaces:** Consumes `repos.EndListingPromotion(ctx, tx, listingID, nil, "removed"|"sold")`.

- [ ] **Step 1: Failing test `TestListingPromotionEndsOnRemovalAndSale`**
  - Promote, `adminSvc.RemoveListing(…, RemoveListingInput{Reason: "x"})` → `GetListingPromotion.EndReason == "removed"`, `EndedAt != nil`; `RestoreListing` then set `status='published'`, `endEarlyAccess` → not in strip, fee == baseFee (Review Focus 1).
  - Promote a second listing, open a deal, run `escrow.markReleased(ctx, tx, d, repos.EscrowTx{})` (pattern in `boosts_review_test.go:61-73`) → `EndReason == "sold"`, and the deal's `fee_bps` is 0.
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement** the two calls (inside the existing transactions; `ended_by` NULL for automatic ends, `actorID` for removal is fine but reason stays `removed`).
- [ ] **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** `Listing promotions end when the listing is sold or removed`

### Task 3: Admin ends early access

**Files:**
- Modify: `server/internal/service/listing_promotions.go`
- Modify: `server/internal/repos/admin_listings.go` (detail adds `public_at`)
- Modify: `server/internal/models/admin_listings.go` (`AdminListingDetail`: `PublicAt *time.Time \`json:"publicAt"\``, `Promotion *ListingPromotion \`json:"promotion"\``)
- Modify: `server/internal/service/admin_listings.go` (`ListingDetail` fills `Promotion` via `GetListingPromotion`)
- Test: `server/internal/service/listing_promotions_test.go`

**Interfaces:**
- Produces: `func (s *AdminService) ShowListingToEveryone(ctx, actorID, listingID uuid.UUID) error` — admin only; lock listing; `409 "Only a published listing in early access can be made public."` unless status `published` and `public_at > now()`; then `repos.ShowListingToEveryone` + `matchSavedSearches(ctx, tx, listingID)`; audit `listing.early_access_ended`.
- `SetListingPromotion` with `EndEarlyAccess: true` does the same in its transaction **only when** the listing is published and in early access (silently skipped otherwise).

- [ ] **Step 1: Failing test `TestAdminEndsEarlyAccess`**
  - early-access published listing: `ListingDetail(...).PublicAt` in the future; non-admin → error; admin → nil error, `public_at <= now()`, audit row; second call → 409 (Review Focus 5); draft listing → 409.
  - another early-access listing: `SetListingPromotion({EndRule:"until_sold", EndEarlyAccess:true})` → in strip immediately; `ListingDetail(...).Promotion.Active == true`.
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** `Admin: end a listing's early access`

### Task 4: HTTP routes and OpenAPI

**Files:**
- Modify: `server/internal/httpserver/admin_listings.go`, `server/internal/httpserver/server.go:~296` (admin group)
- Modify: `server/api/openapi.yaml`, regenerate `clients/web/src/lib/generated/openapi-types.ts`

**Interfaces:**
- `PUT /api/v1/admin/listings/{listingId}/promotion` body `SetListingPromotionInput` → 204
- `DELETE /api/v1/admin/listings/{listingId}/promotion` → 204
- `POST /api/v1/admin/listings/{listingId}/show-to-everyone` → 204
- OpenAPI: schema `ListingPromotion` (all fields required, nullable `endsAt`/`endedAt`, `endRule` enum, `endReason` enum incl. `""`), `SetListingPromotionInput` (`endRule` required), `AdminListingDetail` gains required `publicAt` (nullable) and `promotion` (nullable `ListingPromotion`). Responses 204/400/403/404/409 like `restore`.

- [ ] **Step 1:** Add handlers (pattern of `adminRemoveListing`) and routes.
- [ ] **Step 2:** Update `openapi.yaml`; `cd clients/web && npm run openapi:types`.
- [ ] **Step 3:** `cd server && go build ./... && go test -short ./... && golangci-lint run ./...`; `cd clients/web && npm run typecheck` — all pass (fix web mocks if `AdminListingDetail` fixtures need the new fields).
- [ ] **Step 4: Commit** `API: admin listing promotion and early-access routes`

### Task 5: Admin listing page section

**Files:**
- Modify: `clients/web/src/features/admin/listings-api.ts` (Zod `listingPromotionSchema`, detail schema gets `publicAt`, `promotion`; hooks `useSetListingPromotion(listingId)`, `useEndListingPromotion(listingId)`, `useShowListingToEveryone(listingId)` — all `onSuccess: refresh`)
- Create: `clients/web/src/pages/admin/listing-promotion.tsx` (`PromotionSection({ l }: { l: AdminListingDetail })`)
- Modify: `clients/web/src/pages/admin/listing-page.tsx` (render after `<Actions>`)
- Modify: `clients/web/src/test/mocks/handlers.ts` if it serves admin listing detail
- Test: `clients/web/src/pages/admin/listing-promotion.test.tsx`

Behaviour:
- Heading "Featured promotion" (id for focus).
- Active: "Featured and success fee waived {until <longDate(endsAt)> | until sold | until removed}", note, "Set by {createdByName} on {date}". Button **End promotion** (only when `canAct`). After success, focus the heading.
- Inactive with a past row: "Last promotion ended {date} ({sold|removed|ended by staff|expired})".
- Form (only when `canAct` and status not sold/removed/ended/withdrawn): radio group `For a number of days` (number input) / `Until a date` (date input) / `Until sold` / `Until removed`; Note textarea; checkbox "Also end early access now" shown and ticked by default only when `status === 'published' && publicAt > now`; submit **Feature this listing** (or **Replace promotion** when active). `FormError` for errors.
- Early access line when published and `publicAt > now`: "In early access until {longDate(publicAt)}. It joins the featured strip once public." plus **End early access now** (when `canAct`).
- Static hint: "A promotion only shows once the listing is published and public. Deals opened while it runs carry no success fee."
- `endRuleLabel(rule)` uses exhaustive `switch` with `never` default.

- [ ] **Step 1: Failing tests** (MSW): renders active "until sold" text; submitting days=30 sends `PUT …/promotion` with `{endRule:'days', days:30, note:'', endEarlyAccess:false}`; End sends `DELETE` and focuses the heading; early-access checkbox appears and is checked for an early-access published listing; support (`canAct:false`) sees no buttons.
- [ ] **Step 2: Run** `npm test -- listing-promotion` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** `npm test`, `npm run typecheck`, `npm run lint` → pass.
- [ ] **Step 5: Commit** `Admin web: feature a listing and end its early access`

### Task 6: Seller's Studio card and docs

**Files:**
- Modify: `server/internal/models/promotion.go` (`StudioPromotion.AdminFeature *AdminFeature \`json:"adminFeature"\``; `type AdminFeature struct { EndsAt *time.Time \`json:"endsAt"\` }` — nil endsAt means until sold/removed)
- Modify: `server/internal/service/promotions.go:~400` (fill from the product's current listing's active promotion)
- Modify: `server/api/openapi.yaml`, regenerate types
- Modify: `clients/web/src/features/promotions/schemas.ts`, `feature-card.tsx`, `test/mocks/handlers.ts`
- Modify: `AGENTS.md` (note after "Success fee waiver")
- Test: `server/internal/service/listing_promotions_test.go`, `clients/web/src/features/promotions/promotions.test.tsx`

- [ ] **Step 1: Failing tests** — Go: `promos.Studio(ctx, seller, productID).AdminFeature` nil before, non-nil with nil `EndsAt` for until_sold. Web: card shows "Featured by Product Exit until {date}." / "Featured by Product Exit while this listing is live. No success fee applies to deals opened meanwhile."
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement**; AGENTS.md note: table, active rule, `activeListingPromotionSQL` in `FeaturedListingIDs` and `listingFeeSQL`, ended by `removeListingTx`/`markReleased`, admin early-access route, "a new way a listing leaves the market for good must end its promotion".
- [ ] **Step 4:** full checks: `go test -short ./...`, `make test-server`, `npm run typecheck && npm run lint && npm test`.
- [ ] **Step 5: Commit** `Studio: show an admin promotion on the feature card`
