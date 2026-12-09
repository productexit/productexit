# Runbook: listing boosts

## When to use

Running a paid listing boost: reviewing the ad, and then either building the
campaign by hand in Meta Ads Manager (the epic 32 phase B pilot, sections 2 to
5) or letting the Marketing API run it (phase C, section 8), handling a Meta
rejection, and issuing refunds. Code: `server/internal/service/boosts*.go`,
`ad_creative.go`, `boosts_meta.go`, `internal/metaads`; admin API under
`/api/v1/admin/boosts`.

**Which mode is on?** Admin, Integrations, *Meta ads (boosts)*: "Connected"
means the Marketing API runs every newly approved boost (`fulfilment =
meta_api`); "Not connected" means staff run them by hand (`manual`). A boost
keeps the mode it was launched in.

Product Exit is the advertiser. Every boost runs from **our** ad account and
Page, so a banned ad account stops every boost: never skip the review.

## Before the first sale

- [ ] Business Manager verified; the Facebook Page and Instagram account linked.
- [ ] One ad account in **USD**, a payment method on it, and an **account
      spending limit** set (a second fence on top of each campaign's lifetime
      budget).
- [ ] Decide the special ad category with counsel (see the epic's open
      questions) and set `platform_settings.boost_special_ad_category` (a JSON
      string such as `"FINANCIAL_PRODUCTS_SERVICES"`, or `null`). The admin page
      shows the value staff must pick.
- [ ] Save the `boost_starter` and `boost_growth` catalog entries at
      `/admin/billing/catalog` so they sync to Stripe (unsynced entries can't be
      sold), with `metadata.grants = "boost"`, `duration_days`,
      `media_budget_cents` and `min_reach`.
- [ ] Publish the fees draft that lists boosts (`{{boost_packages}}`, migration
      087) from `/admin/legal`.
- [ ] Turn boosts on: `platform_settings.boost_enabled = true`.

## The queue

`/admin/boosts` has five tabs. Support can read; only admins act (two-factor
on). `/admin/queues` counts *To review* (waiting for staff's approval) and
*Needs refund* (a flagged refund not yet issued).

| Tab | Statuses |
|-----|----------|
| To review | `pending_approval`, `changes_requested`, and `paused` waiting for staff to approve a new ad |
| To launch | `approved`, `scheduled` |
| Running | `running`, `paused` (approved ad) |
| Needs refund | any boost whose flagged refund is more than Stripe has reported refunded (a partial refund leaves the rest here) |
| Done | `completed`, `cancelled`, `rejected`, `needs_refund` |

## 1. Review the ad

Open the boost. The three images (square 1080×1080, vertical 1080×1920,
landscape 1200×628) and the copy are built only from what an anonymous visitor
sees on the listing. Check:

- Nothing makes an earnings promise ("make money", "passive income"). Revenue
  appears only when it is connector-verified and the NDA doesn't hide it.
- The headline and primary text describe the business; no contact details, no
  links (the server refuses them, spelled-out "at"/"dot" and look-alike
  characters included, but read it anyway). A seller can't add revenue claims
  the listing can't make, or the real name while the NDA hides it; your own
  edits can, and the page then lists a warning above the copy. Fix the text
  before approving.
- The listing page itself is fine to send traffic to.

Then **Approve**, **Request changes** (with a note; the seller is emailed and
must edit and approve again), **Edit copy** (the seller must approve your
text), or **Reject** with a reason (full refund flagged, seller emailed). Reject
works only before the boost runs; once it has started, use **End early**. An
approval is for the version on screen: if the seller edited it meanwhile, the
page answers that the ad changed and shows the new one. The boost reaches
`approved` only once both the seller and staff have approved, in either order.
Every action is audited as `boost.*`.

## 2. Build the campaign in Ads Manager

From the admin page (*To launch* tab):

1. **Campaign**: name it exactly as the page shows, `PE-boost-<id8>`.
   Objective **Traffic**. Special ad category as the page shows (none when
   null). Campaign budget optimisation off.
2. **Ad set**: same name. **Lifetime budget = the media budget** shown on the
   page (not the price). Schedule: start now (or the agreed date), end = start +
   the package's days. Optimise for **link clicks**. Audience: the countries,
   minimum age and interests shown under *Targeting* (sanctioned countries are
   already removed; never add a country that isn't listed). Placements:
   automatic.
3. **Ad**: same name, identity = Product Exit's Page (and Instagram account).
   Upload the square image for feed placements and the vertical image for
   stories and reels (asset customisation); use the landscape one for the right
   column if offered. Primary text, headline and description exactly as on the
   page. Call to action **Learn More**. Website URL = the **landing URL** on
   the page (it carries `?src=boost&utm_source=meta&utm_medium=paid_social&utm_campaign=boost-<id8>`;
   don't shorten or edit it, or the visits won't count as paid).
4. Publish and wait for Meta's review. Only when the ad is **Active**, click
   **Mark launched** with the start date and the campaign id (the number in
   Ads Manager's *Campaign ID* column). A start in the past or now makes the
   boost `running` and emails the seller; a later date makes it `scheduled`,
   and the scheduler starts it on the day.

If the listing is renamed while a boost runs, its canonical address changes.
The server's 301 from the old address keeps the query string (re-encoded, up
to 1 KB), so the visits still count as paid; updating the website URL in Ads
Manager from the admin page saves the extra redirect.

## 3. Enter stats every day

In Ads Manager, report by **Day** with the columns Reach, Impressions, Link
clicks and Amount spent, and export the rows for the boost (CSV). On the admin
page either paste the CSV (**Enter daily stats → Paste CSV**) or type each
day. Also enter the campaign's **lifetime reach** (reach doesn't add up across
days; the lifetime figure is what the reach promise is measured against).
Re-entering a day replaces it.

Keep entering stats for two days after a boost ends: the results email to the
seller and the reach refund wait 48 hours for late figures. The reach refund is
flagged only when the results go out; an unspent-media refund is recomputed by
every entry. After the results email the amount the seller was told never goes
down: later figures that raise it update the `boost_refund` task.

## 4. Pauses, resumes and ends

The system pauses and ends boosts itself and, for a boost run by hand, leaves
you a **staff task**, shown on the boost and at `/admin/billing` (a boost run
through the Marketing API needs none: see section 8):

| Event | Boost | Your task |
|-------|-------|-----------|
| Listing goes under offer | `paused` (`under_offer`) | `boost_pause`: pause the campaign |
| Deal cancelled, listing back on sale | resumes; `ends_at` moves out by the paused time | `boost_resume`: resume it and set the new end date |
| NDA now hides something the ad showed (or its verified revenue went) | `paused` (`mask_changed`), new creative to approve | `boost_review`: review the new ad; `boost_pause`; after both approve, `boost_resume`: swap the creative and resume. A boost you had paused stays paused (reason kept) until you **Resume** |
| Under offer for 14 days and the listing still isn't back on sale, or Escrow.com refunded the buyer | `completed` or `cancelled` (`listing_ended`) | `boost_stop`: stop the campaign |
| Listing sold, ended, removed, or seller suspended | `completed` or `cancelled` | `boost_stop`: stop the campaign |
| The entitlement is revoked at `/admin/billing/entitlements` | `cancelled` (`revoked`), no refund flagged | `boost_stop`: stop the campaign |
| A refund is flagged | | `boost_refund`: refund in Stripe (its amount is kept up to date; it closes when nothing is owed) |

Close each task once done. Admins can also **Pause** (reason `staff` or
`platform_rejected`), **Resume** (needs both approvals and a public listing)
and **End early** with a note.

## 5. A Meta rejection

- Before launch (the ad never went Active): read Meta's reason, **Edit copy**
  to fix it (the seller re-approves) and resubmit in Ads Manager. If it can't
  be fixed, **Reject** the boost: a full refund is flagged.
- After launch: **Pause** with reason `platform_rejected`, fix it in Ads
  Manager, then **Resume**; or **End early** (unspent media refunded).

## 6. Refunds

The system computes and flags refunds; staff issue them in Stripe (Payments →
the boost's payment → Refund, the amount the task names). Refunds are in
integer cents, rounded down, and **never more than the seller paid** (a staff
comp or a 100% coupon refunds nothing; a discounted boost at most its price).

| Situation | Refund |
|-----------|--------|
| Cancelled by the seller before running, rejected, or never started (`needs_refund`), with nothing spent | Full price |
| The same, but Meta was already running the campaign | Media budget − spend at once; the rest once the final figures (3 days on) show nothing was spent |
| Ended early because the listing was removed by moderation, the seller was suspended, or the entitlement was revoked | None |
| Ended early because the listing sold, ended, or went under offer and didn't return; staff ended it; or Meta rejected an ad that had already run | Media budget − spend |
| Ran to the end but reach < minimum reach (flagged with the results) | Media budget × (1 − reach / minimum reach) |
| Ran to the end and met the minimum reach | None |

Stripe's `charge.refunded` webhook records the charge's total refunded on the
boost. The `boost_refund` task then shows what is still owed and closes once
nothing is: a partial refund leaves the boost in *Needs refund* for the rest.
A **full** refund also revokes the entitlement; a partial one doesn't. A boost
in `needs_refund` was paid for while its listing could no longer be boosted:
refund it in full. A payment for a product deleted before it arrived has no
boost: its `boost_refund` task (no listing, the seller named) gives the
payment to refund.

## 7. Reporting

`/admin/billing` has a Boosts section (`?days=` sets the period, default 30):
boosts by status, fee revenue (price − media budget), media spend, refunds
flagged and issued, cost per click and per paid listing view, repeat sellers
and the "would you boost again?" answers from the results email. These are
the pilot's go/no-go numbers.

## 8. Automated mode: the Meta Marketing API (phase C)

### Setting it up (once)

1. **Business verification** of Product Exit's Business Manager, with the
   Facebook Page (and Instagram account) linked. The ad account must be in
   **USD** (the launcher refuses an account in another currency than the
   boost's) with a payment method.
2. A Meta developer app with Marketing API **standard access**, and its app
   secret (`META_APP_SECRET`, shared with the Page posts).
3. A **system user** in Business Manager with `ads_management` on **this ad
   account only** and the Page assigned, and a long-lived token for it.
4. An **account spending limit** in Business Manager (Billing, Account spending
   limit): a second fence on top of each ad set's lifetime budget and of
   `platform_settings.boost_max_open_budget_cents` (the sum of media budgets
   of scheduled, running and paused boosts plus the next one, in cents; the
   launcher holds a boost in `approved` above it and `BoostSpendGuardHolding`
   fires).
5. At Admin, Integrations, *Meta ads (boosts)*: `META_AD_ACCOUNT_ID`,
   `META_SYSTEM_USER_TOKEN`, optionally `META_INSTAGRAM_ACTOR_ID`; with
   `META_PAGE_ID` and `META_APP_SECRET` under *Social posts*. The card then
   shows the account status, amount spent and the spending limit left (read
   at most every five minutes).

### Switching from manual to automated

- Finish or launch by hand every boost already in **To launch** first: the
  launcher takes any `approved` boost within a minute of the credentials being
  saved. Boosts already marked launched stay manual to the end (their stats
  are still entered by hand; the syncer never touches them).
- Clearing any of the credentials switches back: the loops stop, and boosts
  approved from then on are run by hand. Boosts already run by the API keep
  `fulfilment = meta_api`; manage them in Ads Manager until the credentials
  are back.

### What the system does

- **Launcher** (`boost_launcher`, every minute): for each approved boost it
  uploads the square and vertical images, then creates the campaign
  (Traffic, the special ad category from
  `platform_settings.boost_special_ad_category`, paused), the ad set (lifetime
  budget = the media budget, end = start + the package's days, link clicks,
  billed on impressions, the countries in `boost_targeting` minus sanctioned
  ones read at that moment, minimum age, the category's interests resolved to
  Meta ids and cached in `platform_settings.boost_interest_ids`; with a special
  ad category only the countries; Advantage+ audience off, so these are hard
  limits), the creative (vertical image in Facebook and Instagram stories and
  reels, square everywhere else, the landing URL, Learn More, as the Page) and
  the ad, then sets all three active. Every object is named
  `PE-boost-<full boost id>` (plus "ad set", "creative <key>", "ad <key>"),
  and each id is saved before the next call: a retry finds what an earlier
  attempt made instead of making it twice. The boost becomes `scheduled` with
  no start date yet.
- **Syncer** (`boost_syncer`, every 30 minutes): reads the ad's review status
  and the campaign's daily and lifetime figures (`boost_daily_stats` rows with
  source `meta_api`; clicks are **link clicks** (`inline_link_clicks`), as in
  manual mode; reach is Meta's lifetime reach; spend is converted to
  cents exactly, fractions of a cent dropped). The **first delivery**
  (`ACTIVE` or impressions) makes the boost `running`, sets its start to then
  and its end to start + the package's days, emails `boost_live` and moves
  the ad set's end to match, so a long Meta review doesn't shorten the boost.
  At its end it is `completed` (the reach refund is flagged with the results, section 6);
  it keeps syncing for **3 days** for Meta's late figures, then freezes the
  totals, and only then do the results email and the final reach refund go
  out. Spend above the media budget by more than 2% fires `BoostOverspend`.
- **Pauses, resumes and ends** (under offer, back on sale, mask changed, sold,
  removed, admin Pause/Resume/End early) record the wanted status; the
  launcher applies it in Meta within a minute (the campaign is set paused or
  active; a resume also moves the ad set's end out by the paused time). A
  changed creative (after a mask change both sides approve) gets a new
  creative and ad in the same ad set, and the old ad is paused. **No
  `boost_pause`, `boost_resume` or `boost_stop` tasks are opened** for these
  boosts.
- **Rate limits** from Meta are waited out; they never count as a failure.
  Any other failure is retried after 1, 5, 15 and 60 minutes; after 5 in a
  row the launcher stops, opens a `boost_launch_failed` task and fires
  `BoostLaunchGaveUp`.

### What staff still do

- Review and approve every ad (section 1). Nothing runs without it.
- On the boost page, the *Meta Marketing API* section shows the campaign, ad
  set, ad and creative ids (links into Ads Manager), the wanted status, the
  status set in Meta, what Meta reports, the last sync and the last error.
  **Force sync** pulls everything now (audited `boost.force_sync`).
  **Pause**, **Resume** and **End early** work as before and drive Meta.
- **A launch that gave up**: read the last error (an inactive account, a
  token without access, the wrong currency, no country left to target), fix
  it, then **Retry the launch** (audited `boost.launch_retried`). If it can't
  be fixed, **Mark launched** is allowed again and you build it by hand.
- **A Meta rejection** (`DISAPPROVED`) after the ad delivered: the boost ends
  (`rejected`, cause `platform_rejected`), its unspent media is flagged and the
  seller gets the results email; there is nothing to retry.
- **A Meta rejection** before it delivered: the boost is `rejected` with Meta's
  feedback on the page, a full refund is flagged, the seller is emailed and a
  `boost_meta_rejected` task opens. Either **Edit copy** to meet the policy
  and **Retry with Meta** (once, before the refund is issued: back to
  `approved`, refund flag cleared, and the launcher makes a new creative and
  ad; the seller's approval stands and the edited text shows in Studio), or
  leave it rejected and issue the refund. A second rejection can't be
  retried.
- Issue flagged refunds in Stripe (section 6) and close the tasks.
- Keep an eye on the account spending limit left (Admin, Integrations).

### Not in this mode

No Meta Pixel, Conversions API, `fbclid` storage or other tracker is added
(32.C5): the campaign optimises for link clicks, which needs none.

## Never

- Add the Meta Pixel, the Conversions API or any other tracker: that needs a
  consent banner and a new Cookie Policy first (Phase D).
- Put a seller's email, phone or any contact detail in an ad, or target a
  country the admin page doesn't list.
