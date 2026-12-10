# Admin listing promotion (featured + fee waived)

## Why

A partner is sending customers to Product Exit on condition that their listing
appears on the featured strip. Admins need to grant that placement by hand, with
no purchase, and the listing's success fee is waived while it runs.

## Goals

- From `/admin/listings/{id}`, an admin promotes one listing, choosing one end rule:
  - **for N days** (stored as `ends_at = now + N days`)
  - **until a date** (stored as `ends_at` = end of that day, UTC)
  - **until sold**
  - **until removed**
- While the promotion is active, the listing is in the featured pool
  (homepage strip and its category's strip) and its success fee is 0.
- An admin can end it early. Setting a new one replaces the current one.
- An admin can end a published listing's early-access window, so a promoted
  listing reaches the featured strip at once.

## Non-goals

- Account-level promotion (the earlier idea was dropped in favour of one listing).
- Changing the featured strip's mechanics: it still shows at most 6, rotates every
  5 minutes, and shows only `published`, public (past early access) listings.
- Waiving listing-plan, featuring or boost prices. Only the success fee is affected.
- Emailing the seller (the arrangement is made off-platform).

## Anti-goals

- A promotion that outlives its listing: a relist or a restored listing must not
  be featured or fee-free by surprise.
- Changing the fee on a deal already open.

## Approaches

- **A. Admin-granted featured entitlement.** Reuses `entitlements`, but those attach
  to the product, not the listing, need a `featured_*` catalog row, and don't map
  to "until sold / removed".
- **B. A `listing_promotions` table (picked).** One row per listing, the end rule,
  who set it, when it ended. Fits "this one negotiated listing" exactly.

## Design

**Migration 093 `listing_promotions`:** `listing_id` (PK, FK listings ON DELETE
CASCADE), `end_rule` (`days` | `date` | `until_sold` | `until_removed`),
`ends_at` (NULL for the open-ended rules), `created_by`, `created_at`, `note`
(optional, admin's reminder of the arrangement), `ended_at`, `ended_by`,
`end_reason` (`admin` | `sold` | `removed` | `expired` derived at read time).

A promotion is **active** when `ended_at IS NULL AND (ends_at IS NULL OR ends_at > now())`
(`repos.activeListingPromotionSQL`).

**Featured:** `repos.FeaturedListingIDs` ORs in an active promotion on the
listing. All existing filters stay (published, `listingPublicSQL`, category).

**Fee:** `repos.listingFeeSQL` returns 0 when the listing has an active promotion
(checked alongside `users.success_fee_waived`). Since `openDeal` snapshots
`deals.fee_bps`, a deal opened while the promotion is active keeps fee 0 to the
end; one opened after it ended pays the normal fee. *(My call, not objected to.)*

**Ending:**
- `removeListingTx` (moderation and suspension) stamps `ended_at`, reason `removed`.
- `markReleased` (sale completes) stamps `ended_at`, reason `sold`.
- Both open-ended rules therefore end on sale *or* removal; a removed listing
  can't sell and a sold one can't be shown, so they differ only as a label of
  what was agreed. Restoring a removed listing does not bring it back.
- While `under_offer` the listing drops off the strip (existing rule) and returns
  if the deal falls through; the promotion keeps running.
- Dated promotions simply stop matching after `ends_at`; no scheduler needed.

**API (admin only, `requireAdmin`, audited):**
- `PUT /admin/listings/{id}/promotion` `{endRule, days?, endsOn?, note?}` →
  `listing.promotion_set`. Refused on `sold`, `removed`, `ended` listings; `days`
  1–3650; `endsOn` must be in the future.
- `DELETE /admin/listings/{id}/promotion` → `listing.promotion_ended`.
- `AdminListingDetail.promotion` (null or the row + `active`).
- `openapi.yaml` updated, types regenerated.

**Ending early access (admin):** `POST /admin/listings/{id}/show-to-everyone`
(`requireAdmin`, audited `listing.early_access_ended`) does what the seller's
`StudioService.ShowToEveryone` does: `repos.ShowListingToEveryone` then
`matchSavedSearches`, in one transaction. Only for a `published` listing whose
`public_at` is still in the future (`409` otherwise). It is independent of the
promotion. A listing promoted while still a draft or in review gets early access
when it publishes as usual; the admin ends it then.

**Admin web (`pages/admin/listing-page.tsx`):** a "Featured promotion" section:
current state ("Featured and fee waived until 12 Jan 2027" / "until sold",
note, set by whom), a form with the four end rules (radio + days or date input),
and an End button. Focus handling per the a11y rules (`aria-disabled` while
pending; focus moves to the section heading after End). A note that it shows only
once the listing is published and public. When the listing is published and in
early access, the section shows "Public on {date}" with an **End early access now**
button, and the promotion form has an "Also end early access now" checkbox,
ticked by default.

**Seller's Studio:** the existing featured-until display (`FeaturedWindow`) also
reports an active promotion, so the seller sees "Featured" without buying.
*(My call.)*

**Tests:** Go integration tests for featured inclusion/exclusion per rule and
expiry, fee 0 at `openDeal`, ending on removal and sale, restore not reviving,
validation; web test for the admin section.

**Docs:** an AGENTS.md note beside the success-fee-waiver one.

## Left to the builder

Exact copy, component layout, and how `FeaturedWindow` merges the promotion's end
(open-ended shows "until sold").
