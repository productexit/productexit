# Epic 32 · Listing boosts and social promotion

**Priority:** P2 (revenue) · **Size:** L overall, built in phases (A: S, B: M, C: L) · **Depends on:** 20, 21, 17, 07

## Goal

A seller can pay to promote their listing beyond the marketplace. Product Exit runs the ads from **its own** brand accounts (Product Exit's Facebook/Instagram page and ad account), with a "Featured on Product Exit" mark, and sends the traffic to the listing page. The seller buys a fixed package, approves the ad, and watches its results in Studio. Separately, every eligible new listing is posted to Product Exit's own social pages for free.

Product Exit is the advertiser of record. The seller never connects an ad account, never sees Ads Manager, and never picks a budget split or a channel.

### Why this design

- **Every ad builds Product Exit's brand** and brings buyers into the marketplace, not only to one listing.
- **One ad account gets smarter with every campaign.** Spend and results build up in one place (and, in a later phase, one retargeting audience).
- **Standard Marketing API access to our own ad account** is all we need, which is much easier than Meta's partner programs for running ads on behalf of others.
- **We control the creative**, so the NDA mask and ad-policy rules are enforced in code, not left to the seller.

### Phases

| Phase | What ships | Size | Exit test |
|-------|-----------|------|-----------|
| **A** | Free auto-posting of new public listings to Product Exit's Facebook Page and X account | S | Posts go out within an hour of a listing becoming public; none leak masked fields |
| **B** | Paid **Boost** packages, sold through the billing catalog, **fulfilled by staff by hand** in Meta Ads Manager (pilot) | M | 10–20 paid boosts run; go/no-go numbers below are measured |
| **C** | Automated fulfilment through the **Meta Marketing API**: campaign creation, pausing, insights sync, results in Studio | L | Staff only review creative; everything else runs itself |
| D | *Out of scope:* Meta Pixel + consent banner + retargeting, Google Ads, X Ads, LinkedIn Ads | — | — |

**Do not start C before B's go/no-go.** B is built so that C replaces only the fulfilment step: the data model, checkout, creative, Studio card and reporting stay the same.

**Go/no-go after the pilot (B → C):** at least 15 boosts sold in 6 weeks; refund or complaint rate under 10 %; at least 25 % of sellers who boosted would buy again (a repeat purchase or "yes" in the follow-up email); cost per NDA request or message from paid visitors that the team considers worth it. The numbers are a proposal for the founders to confirm.

## Current state

- **Billing catalog and entitlements** (epic 20, `service/billing.go`, `service/entitlements.go`): keyed `billing_products`, `metadata.subject = listing` products tie to a Studio product id, Checkout fulfils only on a paid session, `listingPlanGranted`/`scheduleFeatured` (`service/promotions.go`) show how a listing purchase acts inside the fulfilment transaction. `charge.refunded` revokes only on a **full** refund.
- **Featured placements** (epic 21): `featured_7d`/`featured_30d`, `metadata.grants = "featured"`, `PromotionService.RunScheduler`, Studio promotion card (`PromotionService.Studio`), `staff_tasks` queue for premium review calls (`repos/promotions.go`).
- **OG card renderer** (`service/og.go`): draws a branded 1200×630 PNG from `ListingService.Detail(ctx, id, nil)` (the anonymous masked view), cached under `og/` keyed by a hash of what is drawn; `ogStyleVersion` in the key.
- **Listing analytics** (epic 17, `service/analytics.go`): `ClassifySource(src, ref, ownHost)` maps `?src=` and the referrer to `search|direct|social|email_alert|internal|other|ai_agent` (CHECK constraint, last changed in migration 082). `clients/web/src/features/analytics/traffic.ts` already forwards `?src=` on the landing fetch.
- **Go-live hook:** `listingWentLive` (`service/watch.go`) runs at publish and approval, **before** early access ends (`listings.public_at`).
- **Sanctions list:** `loadSanctionedCountries` (`service/eligibility.go`), fails closed.
- **Fees page:** every paid product must appear through `legalPlaceholders` (`service/legal_fees.go`) and a new fees version.
- **Cookies:** only the refresh cookie and cookieless Plausible. AGENTS.md: adding any non-essential tracker means replacing the cookie notice with a real consent banner. **This epic adds no browser tracker** (see 32.C5).

## Rules that apply to every story

1. **Ad and post content comes only from the anonymous masked view**: `ListingService.Detail(ctx, id, nil)`, the same input SEO and the OG card use. Never build creative from unmasked rows. If identity is hidden, the ad says "A SaaS business in {category}" with the generic slug URL (`models.ListingPath` already does this). If financials are hidden, no revenue figure appears.
2. **Only public listings are promoted**: status `published` and `public_at <= now()` (use `listingPublicSQL`). Early access is never shortened by a boost.
3. **No unverified earnings claims in ads.** Revenue appears in ad copy only when `product_verifications.revenue` is passed (connector-verified) and financials aren't masked. Self-reported numbers stay on the listing page. Ad platforms reject "make money" claims, and we are the advertiser.
4. **Product Exit is the advertiser.** Every boost is reviewed by staff before it runs (Phase B and C). Ad account bans would stop every boost, so the review is not optional.
5. **Geo-targeting excludes sanctioned countries**, read through `loadSanctionedCountries` (fails closed).
6. **Never put a seller's contact details or email in a creative, a post, or a third-party API call.** Only listing content.
7. Background work follows the house rules: `safego.Run` per iteration, `metrics.NewLoop` + `loop.Run`, `metrics.Fail` on logged-and-continued errors, `SKIP LOCKED` / dedupe keys so overlapping leaders are safe.

---

## Phase A · Free social auto-posting

### 32.A1 Post new public listings to Product Exit's pages

*As the marketplace, I want every eligible new listing posted to our Facebook Page and X account, so that listings get extra reach and our social accounts grow without manual work.*

**Acceptance criteria**
- Within an hour of a listing becoming public (`public_at` passed, status `published`), one post is created per enabled network, once per listing per network.
- Eligibility is configurable: `platform_settings.social_autopost` = `{"enabled": false, "networks": ["facebook_page", "x"], "plans": ["plus", "premium"]}`. `plans: []` means every plan. Read the plan through `effectivePlanSQL`.
- The seller can opt out per listing (`listings.social_autopost_opt_out`, a checkbox on the publish/plan step, default unchecked, editable while live).
- Post text is built from the masked view: name (or the generic phrase), tagline, category, asking price with currency, verification badges, and the listing URL with `?src=social_post`. Image: a social variant of the OG card (`SEOService.SocialCard`, uploaded as bytes), which shows MRR only under the ad rule (verified, connector-sourced, not masked). A post never contains a field `MaskDetail` hides; a test covers each `nda_hidden` section (mirror `TestSEORespectsNDAMask`).
- A failed post retries with backoff (1, 5, 30 min, then hourly, max 6 attempts) and then is marked `failed` and shown on `/admin/social`.
- With the network's credentials unset, the network is skipped and reported by `integrations.Report`; startup never fails.

**Notes**
- Migration `084_social_posts.sql`:
  ```sql
  CREATE TABLE social_posts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id    UUID NOT NULL REFERENCES listings(id) ON DELETE CASCADE,
    network       TEXT NOT NULL CHECK (network IN ('facebook_page', 'x')),
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'posted', 'failed', 'deleted', 'skipped')),
    external_id   TEXT,
    url           TEXT,
    attempts      INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error    TEXT,
    posted_at     TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (listing_id, network)
  );
  ALTER TABLE listings ADD COLUMN social_autopost_opt_out BOOLEAN NOT NULL DEFAULT false;
  ```
  Plus the `social_autopost` setting row (disabled).
- `service/social.go`: `SocialService.RunPoster` (loop `social_poster`, every 5 min). Each tick: insert `pending` rows for eligible public listings without one (one `INSERT … SELECT … ON CONFLICT DO NOTHING`), then lease due rows (`FOR UPDATE SKIP LOCKED` in one short statement, never held across a network call) and post each in `safego.Call`, at most once (a publish attempt id is stored before the call; an unclear result is flagged in doubt for staff). **Don't hook `listingWentLive`**: it fires before `public_at`.
- Clients: `internal/facebookpage` (Graph API `POST /{page-id}/photos` with `url` = the public OG image URL and `caption`) and `internal/xposts` (API v2 `POST /2/tweets` with media upload). Both take a base URL so tests use a fake server.
- Credentials as `integrations.Defs`: `META_PAGE_ID`, `META_PAGE_ACCESS_TOKEN` (a long-lived Page token from a system user), `X_API_KEY`, `X_API_SECRET`, `X_ACCESS_TOKEN`, `X_ACCESS_SECRET`. Add `checks` entries for the startup report.
- X posting needs a paid X API tier. Confirm the cost before enabling the network; the setting can leave `x` out.
- X caps text at 280 characters (a URL counts as 23). Truncate the tagline, never the URL.
- LinkedIn Company Page posting needs Community Management API approval. Leave it out of this phase and add it as a network value later.

### 32.A2 Take posts down when a listing is removed

*As the marketplace, I want posts for removed listings deleted, so that we don't advertise something moderation took down.*

**Acceptance criteria**
- `removeListingTx` (moderation, suspension, seller removal) marks the listing's `posted` rows for deletion, and the poster deletes them on the network (`status = deleted`). Deletion failures retry like posts.
- Sold listings keep their posts. Under-offer and ended listings keep them too.
- If the NDA mask tightens on a live listing (a section newly hidden that the post showed), its posts are deleted. Store a hash of the masked fields used in the post on the row (`content_hash`) and compare on each tick for listings changed since the last post.

### 32.A3 Admin view

- `/admin/social` (staff read, admin act): recent posts with network, link, status, error; **Retry** and **Delete** buttons (audited `social.retry`, `social.delete`).

---

## Phase B · Paid boosts, fulfilled by hand (pilot)

### 32.B1 Boost packages in the catalog

*As an admin, I want boost packages in the billing catalog, so that pricing changes need no deploy.*

**Acceptance criteria**
- A boost package is a `billing_products` row with `metadata.subject = listing`, `metadata.grants = "boost"`, `metadata.duration_days`, `metadata.media_budget_cents` (the part of the price spent on ads) and `metadata.min_reach` (the delivery promise). The rest of the price is Product Exit's fee.
- Seeded in dev (unsynced): `boost_starter` (7 days) and `boost_growth` (14 days). Proposed prices: USD 299 (media 200) and USD 599 (media 420). **Founders to confirm.**
- `checkPromotionProduct` / `checkListingPurchase` refuse a boost checkout unless: the caller owns the product, the listing is `published` and public, it has no other boost that is `pending_approval`, `approved`, `scheduled` or `running`, and `platform_settings.boost_enabled` is true. Errors: `409 BOOST_NOT_AVAILABLE` with a reason code (`not_public`, `already_boosted`, `disabled`).
- Checkout requires `requireVerifiedEmail` (already true for `POST /billing/checkout`) and `screenParty` for the seller (money flows through us to ad platforms on their behalf; keep the screening consistent with other paid market actions).
- `{{boost_packages}}` is added to `legalPlaceholders` (price, days, minimum reach of each active synced package, or "Boosts: Not on sale at the moment."), and a new fees-text version that uses it is written as a migration draft. Bump `feesMigration` in `legal_fees_test.go`.

### 32.B2 Boost record created on payment

*As a seller, I want my boost to start being prepared as soon as I pay, so that I don't need to do anything else except approve the ad.*

**Acceptance criteria**
- In the fulfilment transaction (next to `listingPlanGranted`), a `grants = boost` entitlement creates one `boost_campaigns` row in `pending_approval` and snapshots the creative (32.B3).
- One entitlement makes exactly one boost (`entitlement_id` unique).
- The seller gets `boost_review_ready` (outbox, `Always`, path to the Studio card): "Your ad is ready to review."
- If the listing stopped being eligible between checkout and payment, the boost is created in `needs_refund` and staff are notified (staff task), the seller gets `boost_not_started`. Never drop a payment silently.

**Notes**
- Migration `085_listing_boosts.sql`:
  ```sql
  CREATE TABLE boost_campaigns (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entitlement_id   UUID NOT NULL UNIQUE REFERENCES entitlements(id),
    product_id       UUID NOT NULL REFERENCES products(id),
    listing_id       UUID NOT NULL REFERENCES listings(id),
    user_id          UUID NOT NULL REFERENCES users(id),
    package_key      TEXT NOT NULL,
    media_budget_cents BIGINT NOT NULL CHECK (media_budget_cents > 0),
    currency         TEXT NOT NULL DEFAULT 'USD',
    duration_days    INT NOT NULL,
    min_reach        INT NOT NULL,
    status           TEXT NOT NULL CHECK (status IN (
                       'pending_approval', 'changes_requested', 'approved', 'scheduled', 'running',
                       'paused', 'completed', 'cancelled', 'rejected', 'needs_refund')),
    pause_reason     TEXT,          -- under_offer | mask_changed | staff | platform_rejected
    creative         JSONB NOT NULL, -- copy, image keys, content_hash, version
    seller_approved_at TIMESTAMPTZ,
    staff_approved_at  TIMESTAMPTZ,
    staff_approved_by  UUID REFERENCES users(id),
    starts_at        TIMESTAMPTZ,
    ends_at          TIMESTAMPTZ,
    paused_seconds   BIGINT NOT NULL DEFAULT 0,
    fulfilment       TEXT NOT NULL DEFAULT 'manual' CHECK (fulfilment IN ('manual', 'meta_api')),
    external         JSONB NOT NULL DEFAULT '{}'::jsonb, -- meta campaign/adset/ad/creative ids
    spend_cents      BIGINT NOT NULL DEFAULT 0,
    impressions      BIGINT NOT NULL DEFAULT 0,
    reach            BIGINT NOT NULL DEFAULT 0,
    clicks           BIGINT NOT NULL DEFAULT 0,
    last_synced_at   TIMESTAMPTZ,
    refund_flagged_at TIMESTAMPTZ,
    refund_reason    TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE UNIQUE INDEX boost_one_active_per_listing ON boost_campaigns (listing_id)
    WHERE status IN ('pending_approval', 'changes_requested', 'approved', 'scheduled', 'running', 'paused');

  CREATE TABLE boost_daily_stats (
    boost_id    UUID NOT NULL REFERENCES boost_campaigns(id) ON DELETE CASCADE,
    day         DATE NOT NULL,
    impressions BIGINT NOT NULL DEFAULT 0,
    reach       BIGINT NOT NULL DEFAULT 0,
    clicks      BIGINT NOT NULL DEFAULT 0,
    spend_cents BIGINT NOT NULL DEFAULT 0,
    source      TEXT NOT NULL CHECK (source IN ('manual', 'meta_api')),
    PRIMARY KEY (boost_id, day)
  );
  ```
  Plus settings rows: `boost_enabled` (false), `boost_targeting` (32.B5), `boost_special_ad_category` (`null` until decided, see Open questions).
- Status changes go through one function, `BoostService.transition(tx, id, from []string, to string, reason)`, which locks the row, checks the move is allowed, and writes `audit_log` (`boost.<status>`). The allowed moves:

  ```
  pending_approval ⇄ changes_requested
  pending_approval → approved (seller + staff both approved) → scheduled → running
  running ⇄ paused
  running | paused → completed (ends_at reached) | cancelled
  any pre-running state → rejected | needs_refund | cancelled
  ```
- Money stays in integer cents. Media budget and fee are separate columns so `/admin/billing` can report fee revenue apart from pass-through ad spend.

### 32.B3 Ad creative from the masked listing

*As a seller, I want a ready-made, good-looking ad for my listing, so that I don't have to design one.*

**Acceptance criteria**
- `renderAdCreative(d models.ListingDetail, logo image.Image, format)` in `service/ad_creative.go` draws three formats from the masked view: **square 1080×1080** (feed), **vertical 1080×1920** (stories/reels), **landscape 1200×628** (right column, link ads). Each carries the Product Exit mark and a "Featured on Product Exit" band. Reuse the OG drawing helpers (`newOGFaces`, `wrap`, `drawText`, `ogMark`); factor them out rather than copy them.
- Copy is generated from templates with Meta's limits: headline ≤ 40 characters (name or generic phrase), primary text ≤ 125 characters (tagline + category + "Asking {price}"), description ≤ 30 characters ("Verified revenue" only under rule 3). Templates live in code, not the DB, so the policy rules stay testable.
- The snapshot in `boost_campaigns.creative` holds the copy, the storage keys of the three PNGs (under `ads/<boost id>/`, content-addressed like `og/`), the `content_hash` of the masked fields used, and `creative_version`.
- The seller may edit the **headline and primary text only** (within the limits, plain text, no URLs, no emails, no phone numbers: reuse the strip rules from agreement fields). Editing sends it back to staff review. Images are not editable in this epic.
- Tests: for each `nda_hidden` section, a listing with that section hidden produces no creative text or image input containing it (mirror `TestSEORespectsNDAMask`); revenue appears only when verified and not masked.

### 32.B4 Studio: buy, preview, approve, follow

*As a seller, I want to buy a boost, see exactly what will run, approve it, and see the results, all on my listing page.*

**Acceptance criteria**
- A **Boost** card on `/studio/listings/:productId` (in `features/promotions/`, beside the featuring card):
  - *Not boosted:* the packages on sale (price, days, "reaches at least N people"), what's included, and what's not promised (no guaranteed buyers or offers). Buying goes through `POST /billing/checkout` as for featuring. Disabled with a reason when not eligible (draft, early access, under offer, already boosted).
  - *Pending approval:* previews of the three formats with the copy, as Meta would show them (a simple mock frame, not Meta's UI), **Approve**, and **Edit text**.
  - *Waiting for Product Exit review / scheduled:* status and the expected start.
  - *Running / paused / completed:* reach, impressions, clicks, spend vs. media budget, days left, a daily chart (`boost_daily_stats`), and from our own analytics the listing views from `source = paid` during the boost, plus NDA requests, messages, watches and offers **during the boost window** (counts only, labelled "during your boost", never "caused by").
  - *Paused:* the reason in plain words ("Paused while the listing is under offer").
- Endpoints (owner only, 404 otherwise; `lockOwnedContent` does not apply, a live listing is the point):
  - `GET /studio/products/{id}/boost` → current boost (or null) + history + packages on sale + eligibility.
  - `GET /studio/products/{id}/boost/creatives/{format}.png` → the preview image.
  - `PUT /studio/products/{id}/boost/copy {headline, primaryText}` (`requireVerifiedEmail`; refused after approval).
  - `POST /studio/products/{id}/boost/approve` (`requireVerifiedEmail`).
  - `POST /studio/products/{id}/boost/cancel`, allowed **only before it starts running**; this flags a full refund (see 32.B7).
- Update `openapi.yaml`, run `npm run openapi:types`, and Zod-parse every response. Focus moves to the new status after Approve (the button removes itself), per the accessibility rules; use `SubmitButton`.

### 32.B5 Staff review and manual fulfilment

*As staff, I want a queue of boosts to review and run, so that nothing goes live that could get our ad account banned, and the pilot runs without the API.*

**Acceptance criteria**
- `/admin/boosts` (staff read, admin act; `requireStaff`/`requireAdmin`; MFA rules as other admin routes): tabs **To review**, **To launch**, **Running**, **Needs refund**, **Done**. `/admin/queues` counts *To review* + *Needs refund*.
- A boost's page shows the creative, the listing (staff view), the targeting the boost will use, and the history. Actions (each audited `boost.*`):
  - **Approve** (needs the seller's approval first, or approve first and wait for the seller; whichever is second moves it to `approved`).
  - **Request changes** with a note (emails the seller `boost_changes_requested`).
  - **Edit copy** (staff edits are shown to the seller; the seller must re-approve).
  - **Reject** with a reason (flags a full refund).
  - **Mark launched** (Phase B): enter the start date and the Meta campaign id (`external.meta_campaign_id`) → `running`, sets `starts_at`/`ends_at`, emails `boost_live`.
  - **Enter daily stats** (Phase B): impressions, reach, clicks, spend per day (form, or paste a CSV row exported from Ads Manager). Updates the totals.
  - **Pause / resume / end early** with a reason.
- **Targeting defaults** (shown to staff, used by Phase C) come from `platform_settings.boost_targeting`:
  ```json
  {"countries": ["US","CA","GB","AU","NZ","IE","DE","NL","SE","DK","NO","FI","FR","ES","IT","PT","AT","BE","CH","SG"],
   "ageMin": 25,
   "byCategory": {"saas": {"interests": ["Entrepreneurship", "Software as a service", "Indie Hackers"]}, "default": {"interests": ["Entrepreneurship", "Small business"]}}}
  ```
  The service removes sanctioned countries (`loadSanctionedCountries`) every time it reads this, so a stale setting can't target one. Interest names are resolved to Meta ids in Phase C.
- A pilot runbook, `docs/runbooks/boosts.md`: how to build the campaign in Ads Manager from the admin page (naming `PE-boost-<id8>`, lifetime budget = media budget, schedule, objective **Traffic** optimised for link clicks, the special ad category if one applies, the landing URL from the admin page), how to enter stats daily, how to handle a Meta rejection.

### 32.B6 Paid traffic in seller analytics

**Acceptance criteria**
- New view source `paid`. Migration widens `listing_views_source_check` (and nothing else). `ClassifySource` maps `src` values `boost` and `paid` to `paid` before the referrer check, so a Facebook referrer with `src=boost` counts as paid, not social. Social auto-posts use `src=social_post` → `social`.
- The landing URL for every boost is `ListingPath(...) + "?src=boost&utm_source=meta&utm_medium=paid_social&utm_campaign=boost-<id8>"`. `traffic.ts` already forwards `src`; make sure the SPA strips nothing it needs and that `utm_*` don't break the slug redirect (`navigate(replace)` must keep the query string; add a test).
- The Studio analytics source chart labels it "Boost (paid)". Paid views count as people (unique visitors) like any other human view.
- Plausible: the `utm_*` tags show boosts as a campaign with no code change.

### 32.B7 Pausing, ending and refunds

*As a seller, I want my boost to stop spending when my listing can't be bought, and to get money back when Product Exit didn't deliver.*

**Acceptance criteria**
- **Under offer:** when a listing goes `under_offer` (`openDeal`), a running boost is paused (`pause_reason = under_offer`). If the listing returns to `published` (walk-away, dispute cancel), it resumes and `ends_at` moves out by the time paused (`paused_seconds`). If the deal completes, it ends (`completed`). In Phase B these create staff tasks ("pause in Ads Manager"); in Phase C the API does it.
- **Removed, suspended, ended, sold:** `removeListingTx`, `suspendMarketActivity` and `markReleased` end any active boost in the same transaction (`cancelled` for removal/suspension, `completed` for sold).
- **Mask changed:** if a section hidden by the NDA now covers something the creative showed (compare `content_hash` with a re-render of the masked fields; run on listing edits and NDA setting changes), the boost is paused (`mask_changed`) and the seller must approve a new creative.
- **Refund policy (proposal, founders to confirm):**
  | Situation | Refund |
  |-----------|--------|
  | Cancelled by the seller before running, rejected by staff or by Meta before it delivered, or never started (`needs_refund`), with nothing spent | Full |
  | The same, but the Meta campaign was already switched on | Unspent media budget until Meta's final figures show nothing was spent, then full |
  | Ended early because the listing was removed by moderation, the seller was suspended, or staff revoked the entitlement | None |
  | Ended early because the listing sold, or went under offer and didn't return (14 days, or the deal ended with the listing off sale); staff ended it; Meta rejected an ad that had run | Unspent media budget (media budget − spend) |
  | Ran to the end but reach < `min_reach` | Media budget × (1 − reach / min_reach), rounded down to the cent, flagged with the results email |
  | Ran to the end and met `min_reach` | None |

  No refund is more than the price paid (comps and 100% coupons refund nothing). `refund_cents` is the total due; it is outstanding while above `refund_issued_cents`, so a partial Stripe refund leaves the rest flagged. After the results email the amount only goes up.
- The system **computes and flags** the refund (`refund_flagged_at`, `refund_reason`, amount in the admin view) and staff issue it in Stripe, as the plan refund flow does today. A full refund revokes the entitlement through the existing `charge.refunded` handling; a partial one does not, which is correct here.
- Emails (all through the outbox, category `reports` except where noted): `boost_review_ready` (Always), `boost_changes_requested` (Always), `boost_live`, `boost_paused`, `boost_resumed`, `boost_ended` (results summary: reach, clicks, paid views, NDA requests/messages/offers during the boost, link to Studio), `boost_not_started` (Always). Add each as an `emailtpl.Def`. Never put the seller's email or a buyer's identity in the data.

### 32.B8 Admin reporting

- `/admin/billing` gets a **Boosts** section: count by status, fee revenue (price − media budget) and media spend for the period, refunds flagged and issued, average cost per click and per paid listing view. These are the go/no-go numbers.
- A follow-up question in `boost_ended`: "Would you boost again?" with two links (`POST` endpoints with HMAC tokens, like unsubscribe; store the answer on the boost row).

---

## Phase C · Automated fulfilment through the Meta Marketing API

Start only after the Phase B go/no-go. Phase C replaces "Mark launched", "Enter daily stats" and the pause/resume staff tasks; staff still approve every creative.

### 32.C1 Meta Marketing API client

**Acceptance criteria**
- `internal/metaads`: a small client over the Graph API (version pinned in one constant, base URL overridable for tests) covering: upload image (`/act_{id}/adimages`), create campaign, ad set, ad creative and ad; update status (`ACTIVE`/`PAUSED`); read insights (`/insights` with `time_increment=1`, fields `impressions,reach,clicks,spend`); read ad review status (`effective_status`, `ad_review_feedback`); search interests (`/search?type=adinterest`).
- Credentials as `integrations.Defs`: `META_AD_ACCOUNT_ID`, `META_SYSTEM_USER_TOKEN` (a system user in Product Exit's Business Manager with `ads_management` on that ad account only), `META_PAGE_ID` (shared with 32.A1), `META_INSTAGRAM_ACTOR_ID` (optional), `META_APP_SECRET` (for `appsecret_proof` on every call). Never logged; client errors redact the token. With none set, boosts stay `fulfilment = manual`.
- Handles Meta rate limiting (`x-business-use-case-usage`, error codes 17/32/613) by backing off and leaving the row for the next tick; never fails a boost because of throttling.
- Tests use a fake Graph server.

### 32.C2 Launcher

**Acceptance criteria**
- `BoostService.RunLauncher` (loop `boost_launcher`, every minute) claims `approved` boosts with `FOR UPDATE SKIP LOCKED`, sets `fulfilment = meta_api`, and creates in order: images → campaign → ad set → creative → ad, **saving each external id on the row before the next call** so a crash resumes instead of duplicating. Every object's name contains `PE-boost-<id>`; before creating one, look it up by name and reuse it if it exists (retries after a lost response).
- Campaign: objective `OUTCOME_TRAFFIC`, `special_ad_categories` from `platform_settings.boost_special_ad_category`, created **paused**.
- Ad set: **lifetime budget = `media_budget_cents`**, `end_time` = `ends_at` (so Meta itself enforces both the cap and the end), optimisation `LINK_CLICKS`, billing `IMPRESSIONS`, targeting from 32.B5 (countries minus sanctioned, interests resolved to ids and cached in the setting's resolved form), placements automatic.
- Creative: link ad with the square image in feed and the vertical image in stories (asset customisation), the landing URL from 32.B6, CTA **Learn More**, identity = Product Exit's Page.
- Then set everything `ACTIVE` → boost `scheduled`; it becomes `running` when the first insights or `effective_status = ACTIVE` arrive.
- **Meta rejection** (`effective_status = DISAPPROVED`): boost → `rejected` with Meta's feedback stored, staff task opened, full refund flagged, seller emailed. Staff can edit the copy and **Retry** once (back to `approved`).
- Spend guard: before activating, check that the sum of media budgets of `scheduled`/`running` boosts plus this one stays under `platform_settings.boost_max_open_budget_cents`; otherwise hold it in `approved` and alert. Also set an **ad account spending limit** in Business Manager (runbook) as a second fence.

### 32.C3 Syncer

**Acceptance criteria**
- `BoostService.RunSyncer` (loop `boost_syncer`, every 30 min) for each `scheduled`/`running`/`paused` boost with `fulfilment = meta_api`: pulls daily insights into `boost_daily_stats` (upsert, `source = meta_api`), updates totals, picks up review status changes, and moves the boost to `completed` once `ends_at` has passed and the final day is synced (Meta reports late: sync completed boosts for 3 more days before freezing the totals and computing any reach refund).
- Pauses and resumes from 32.B7 call the API from the syncer (the transaction records the wanted state in `external.desired_status`; the syncer makes Meta match it). This keeps API calls out of request transactions.
- Spend is read in the ad account currency (USD) and stored in cents with `big.Rat`-safe parsing (Meta sends decimal strings); never floats.
- A spend reading above the media budget by more than 2 % raises a metric and an alert (`deploy/monitoring/`); Meta's lifetime budget should prevent it.

### 32.C4 Admin controls in Phase C

- The admin boost page shows the Meta object ids with links into Ads Manager, the last sync, the desired vs. actual status, and **Force sync**, **Pause**, **Resume**, **End now** (audited).
- `/admin/integrations` shows the Meta connection state (token valid, ad account status, spend limit remaining) from a cheap `GET /act_{id}?fields=account_status,amount_spent,spend_cap` call cached for 5 minutes.

### 32.C5 No browser tracking in this epic

- **Do not add the Meta Pixel, the Conversions API, `fbclid` storage or any other ad tracker.** They are non-essential trackers: adding them requires replacing the cookie notice with a real consent banner, a new Cookie Policy version (`TestCookiePolicyDraftInventory`), CSP changes in `security-headers.conf`/`headers.ts`, and privacy-policy sub-processor changes. Optimising for link clicks needs none of that. Retargeting and conversion optimisation are Phase D, its own epic.

---

## Operations checklist (before Phase B sells anything)

- [ ] Meta Business Manager for Product Exit, **business verification** done, Facebook Page and Instagram account linked.
- [ ] One ad account in USD, a payment method on it, an **account spending limit** set.
- [ ] Decide the special ad category with counsel (see Open questions) and run one test campaign to see how review treats a business-for-sale ad.
- [ ] Draft the Boost terms: what's promised (minimum reach, duration), what isn't (no buyers, offers or sale guaranteed), refunds, ad review rights. Add them to the Terms or fees page as a new version.
- [ ] Phase C: a Meta developer app with Marketing API **standard access**, a system user with `ads_management` on the ad account, a long-lived token stored in `/admin/integrations`.
- [ ] Phase A: Page access token; X API tier bought if X is enabled.

## Open questions for the founders

1. **Prices and package sizes.** Proposed USD 299 / 7 days (media 200) and USD 599 / 14 days (media 420).
2. **Refund policy** (table in 32.B7): especially the "sold early" case. A sale during the boost is the outcome the seller wanted; refunding unspent media is generous but simple to explain.
3. **Special ad category.** Meta may treat "buy a business" as `FINANCIAL_PRODUCTS_SERVICES`, which limits age, gender and detailed targeting. Get a ruling from the test campaign and counsel; the setting supports either answer.
4. **Who may boost.** Any plan, or Plus/Premium only? The plan leaves it open (`checkListingPurchase` can read a setting).
5. **Auto-posting scope.** All public listings, or only paid plans (the default above)?
6. **Should a boost include a featured placement** (bundle with `featured_7d`)? Not in this epic; easy to add as a package later.

## Out of scope

- Meta Pixel, Conversions API, consent banner, retargeting and lookalike audiences (Phase D, a new epic).
- Google Ads, X Ads, LinkedIn Ads and TikTok.
- Seller-uploaded images or video in ads.
- Seller-chosen budgets, targeting or channels.
- Promoting listings that are not public (drafts, early access) or buyers' profiles.
- Attribution beyond "during the boost" counts.

## Definition of done

The general definition in `README.md`, plus: an `AGENTS.md` Gotchas entry covering rules 1–5, the refund flags, the `paid` view source and the no-tracker rule; `docs/runbooks/boosts.md`; every new loop instrumented (`TestEveryStartedLoopIsInstrumented`); NDA-mask tests for posts and creatives.
