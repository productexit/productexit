# Runbook: listing boosts (pilot, fulfilled by hand)

## When to use

Running a paid listing boost in Meta Ads Manager during the epic 32 phase B
pilot: reviewing the ad, building the campaign, entering its daily stats,
pausing or ending it, handling a Meta rejection, and issuing refunds. Code:
`server/internal/service/boosts*.go`, `ad_creative.go`; admin API under
`/api/v1/admin/boosts`.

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
| To review | `pending_approval`, `changes_requested` |
| To launch | `approved`, `scheduled` |
| Running | `running`, `paused` |
| Needs refund | any boost with a flagged refund that Stripe hasn't reported as refunded |
| Done | `completed`, `cancelled`, `rejected`, `needs_refund` |

## 1. Review the ad

Open the boost. The three images (square 1080×1080, vertical 1080×1920,
landscape 1200×628) and the copy are built only from what an anonymous visitor
sees on the listing. Check:

- Nothing makes an earnings promise ("make money", "passive income"). Revenue
  appears only when it is connector-verified and the NDA doesn't hide it.
- The headline and primary text describe the business; no contact details, no
  links (the server refuses them, but read it anyway).
- The listing page itself is fine to send traffic to.

Then **Approve**, **Request changes** (with a note; the seller is emailed and
must edit and approve again), **Edit copy** (the seller must approve your
text), or **Reject** with a reason (full refund flagged, seller emailed). The
boost reaches `approved` only once both the seller and staff have approved, in
either order. Every action is audited as `boost.*`.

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

If the listing is renamed while a boost runs, its canonical address changes;
the server's redirect drops the query string, so update the website URL in
Ads Manager from the admin page.

## 3. Enter stats every day

In Ads Manager, report by **Day** with the columns Reach, Impressions, Link
clicks and Amount spent, and export the rows for the boost (CSV). On the admin
page either paste the CSV (**Enter daily stats → Paste CSV**) or type each
day. Also enter the campaign's **lifetime reach** (reach doesn't add up across
days; the lifetime figure is what the reach promise is measured against).
Re-entering a day replaces it.

Keep entering stats for two days after a boost ends: the results email to the
seller and the final reach refund wait 48 hours for late figures, and any
entry made before the refund is issued recomputes it.

## 4. Pauses, resumes and ends

The system pauses and ends boosts itself and leaves you a **staff task**
(shown on the boost and at `/admin/billing`):

| Event | Boost | Your task |
|-------|-------|-----------|
| Listing goes under offer | `paused` (`under_offer`) | `boost_pause`: pause the campaign |
| Deal cancelled, listing back on sale | resumes; `ends_at` moves out by the paused time | `boost_resume`: resume it and set the new end date |
| NDA now hides something the ad showed | `paused` (`mask_changed`), new creative to approve | `boost_pause`; after both approve the new ad, `boost_resume`: swap the creative and resume |
| Listing sold, ended, removed, or seller suspended | `completed` or `cancelled` | `boost_stop`: stop the campaign |
| A refund is flagged | | `boost_refund`: refund in Stripe |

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
the boost's payment → Refund, amount as flagged). Refunds are in integer
cents, rounded down.

| Situation | Refund |
|-----------|--------|
| Cancelled by the seller before running, rejected, or never started (`needs_refund`) | Full price |
| Ended early because the listing was removed by moderation or the seller was suspended | None |
| Ended early because the listing sold, ended, or went under offer and didn't return; or staff ended it | Media budget − spend |
| Ran to the end but reach < minimum reach | Media budget × (1 − reach / minimum reach) |
| Ran to the end and met the minimum reach | None |

Stripe's `charge.refunded` webhook records the refund on the boost (full or
partial) and closes the `boost_refund` task. A **full** refund also revokes
the entitlement; a partial one doesn't. A boost in `needs_refund` was paid for
while its listing could no longer be boosted: refund it in full.

## 7. Reporting

`/admin/billing` has a Boosts section (`?days=` sets the period, default 30):
boosts by status, fee revenue (price − media budget), media spend, refunds
flagged and issued, cost per click and per paid listing view, repeat sellers
and the "would you boost again?" answers from the results email. These are
the pilot's go/no-go numbers.

## Never

- Add the Meta Pixel, the Conversions API or any other tracker: that needs a
  consent banner and a new Cookie Policy first (Phase D).
- Put a seller's email, phone or any contact detail in an ad, or target a
  country the admin page doesn't list.
