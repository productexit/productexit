# Go-to-market agents: design

**Date:** 2026-12-02 · **Status:** approved 2026-12-02 · **Related:** `docs/GO_TO_MARKET.md`, `docs/go-to-market/sellers.md`

## Why

Product Exit hasn't launched. The go-to-market plan assumes two founders spending more than half their time on it (50 personal seller messages a week, two articles a week, buyer outreach, a weekly review). The real budget is **one to two hours a week**.

Most of that plan is research, drafting and routine follow-up. Scheduled AI agents do that work, and the founder spends their hour or two **approving and sending**, the one part that has to come from a person. The goal is to run the plan as if far more time were going into it, without turning into a spam operation that burns the brand in a small community.

This is the first of three projects. The other two are product work and get their own designs later:

1. **This one:** agents plus a review queue (pre-launch, supply first).
2. Buyer triggers in the product (real watcher counts, "fits your budget", offer deadlines).
3. Automatic listing and sale announcements to social channels.

## Goals

- Every week, without the founder's help: about 50 new tiered seller leads, a drafted first message for each A/B lead, follow-ups due, buyer leads with drafted replies, and a Monday brief.
- A guide drafted every two weeks, as a pull request.
- Reach the plan's 500-seller list in about four to five weeks.
- Founder time stays at or below two hours a week.

**Measures** (recorded in the sheet, read in the brief): leads added, messages sent, reply rate, calls booked, listings published from outreach, founder minutes spent (self-reported).

## Non-goals

- Any change to the product's code. In-product AI (a buyer question assistant, personalised notifications) waits until after launch.
- Social posting and listing announcements (project 3).
- Paid ads, newsletter sponsorships, partnerships.

## Anti-goals (failure even if it "works")

- **Anything sent to a stranger without the founder approving it.** No auto-DMs, auto-emails or auto-replies on X, Reddit, Indie Hackers or anywhere else.
- Messages that read as generic AI outreach. A draft that only swaps in a product name is a failure.
- Contacting a seller through a competitor's messaging system (TrustMRR, Flippa, Microns, Acquire), contacting someone twice after no reply, or contacting anyone who asked not to be contacted.
- Personal data in the git repo.
- Claims the product can't back: fees other than what `platform_settings` holds today (1.5% seller success fee, no buyer fee, buyer pays Escrow.com's fee), invented sales numbers, or promises about features that aren't built.

## Constraints

- **Outreach rules** in `docs/go-to-market/sellers.md` §4 apply in full: the founder's own product's channels only, one message and one follow-up, the source recorded for every contact (GDPR, CAN-SPAM), delete on request, re-check that the listing is still live before writing.
- **Blocked sources.** Indie Hackers returns 403, and Reddit and saasforsale.com block automated reads. Agents record those leads as `needs_browser` with the URL and the reason, and don't work around the blocks.
- **Public data only.** No scraping behind logins, no buying lists, no guessed email addresses.
- **Tiers** are those in `sellers.md` §2 (A, B, C, X). Tier C is not contacted in Phase 0. Tier X is parked for managed sales.

## Approaches considered

1. **Agents outside the product, review queue in Google Sheets (chosen).** Scheduled cloud agents research and draft, then write rows to a private sheet. Needs no product code, starts before launch, and keeps contact data out of the product and the repo. Downside: two systems, and the sheet's columns are the only interface the agents and the founder share.
2. **A growth screen inside Product Exit's admin.** Tidier in the long run, but weeks of building before anything comes out of it, at the moment launch supply matters most. It would also put prospect data (people who never signed up) in the production database.
3. **Fully automatic sending.** Rejected: banned by X and Reddit, recognised instantly by indie founders, and against the plan's own rule ("automate research, never the message").

**Picked:** 1, by the founder, with the queue in **Google Sheets** (also the founder's choice).

## Design

### The sheet (in the founder's Google Drive, private)

| Tab | One row per | Written by |
|---|---|---|
| `Sellers` | product | Seller scout adds rows; drafter fills drafts; founder fills status columns |
| `Buyers` | person or post looking to acquire | Buyer scout |
| `Do not contact` | person, product or domain | Founder (agents read it first, every run) |
| `Brief` | week | Weekly brief agent |
| `Settings` | setting (`site_live`, site URL) | Founder |
| `Voice` | approved message (draft and the version actually sent) | Founder pastes edits; drafter reads the latest ones |

`Sellers` columns follow `sellers.md` §5: product, URL, source, tier, revenue shown + date seen, signal (why they might sell), contact route (where, e.g. "contact form on site", not a scraped address), **draft**, **follow-up draft**, status, sent date, follow-up due, reply, call booked, listed, notes, added by, added on.

**Status flow:** `new` → `drafted` → `approved` → `sent` → `followed_up` → `replied` / `no_reply` → `call` → `listed` | `declined` | `do_not_contact`. Also `needs_browser` and `parked` (tier C/X).

**Ownership rules** (so agents never clobber the founder's work):
- Agents only append rows and fill empty agent-owned cells (`draft`, `follow-up draft`, research fields). They never edit status, reply, notes or any cell the founder has changed.
- De-duplicate on the product's root domain (and URL for listings without one). A product already in the sheet is never added again.
- Before drafting, check `Do not contact` and that the row's status is still `new`.

### The agents

Each is a Claude Code scheduled cloud task. Its instructions live in the repo at `docs/go-to-market/agents/<name>.md` (no personal data), so they're versioned and reviewable; the scheduled task points to that file.

| Agent | When | Does |
|---|---|---|
| **Seller scout** | Weekly (Mon, early) | Works the sources in `sellers.md` §5, in that order of yield, until it has ~50 new rows. Tiers each lead, records the signal and the contact route. Re-checks existing `new` rows and marks sold or withdrawn ones `declined` with a note. |
| **Outreach drafter** | Weekly, after the scout | For each A/B row in `new`: reads the product's site and the founder's public posts, writes a first message in the style of Appendix A of `GO_TO_MARKET.md` and the `Voice` tab, sets `drafted`. For each `sent` row past 5 days with no reply, writes the one follow-up. Notes the channel the draft is for (email, X DM, contact form), since length differs. |
| **Buyer scout** | Weekly | Finds public "looking to acquire a SaaS / micro-SaaS" posts (X, Indie Hackers, LinkedIn, acquisition communities that are publicly readable), adds them to `Buyers` with a drafted reply (Appendix A, buyer template). |
| **Content writer** | Every other week | Picks the next guide from the content plan (`GO_TO_MARKET.md` §3.1) that doesn't already exist in `server/content/guides/`, drafts it with valid frontmatter, links to `/valuation` where it fits, and opens a pull request. Never merges. |
| **Weekly brief** | Mon, after the others | Writes one row to `Brief`: what's waiting for approval, last week's sends and replies, the funnel numbers, the one thing to do this week. |

**Drafting rules** (in every drafting agent's instructions): first line specific to that founder's product or post; no flattery filler; under 90 words for DMs; the fee stated exactly as above; one question at the end; never claim a sale, number or feature that isn't real; never mention that a competitor's listing is where we found them.

### The founder's weekly hour

1. Read the `Brief` row (2 minutes).
2. Go through `drafted` rows: edit, set `approved`, send from your own account, set `sent`. Paste anything you rewrote into `Voice`.
3. Do the `needs_browser` rows if there's time.
4. Merge or close the guide pull request.
5. Record replies and calls.

## Left to the builder

- Exact prompt wording for each agent, and the schedule times.
- Column order and sheet formatting (validation lists for status and tier help).
- How the cloud task reaches the sheet. **Verify first** that scheduled cloud tasks can use the Google Drive / Sheets connector with write access; if they can't, fall back to the agent writing a CSV to a private location the founder imports, and say so.
  - **Verified 2026-12-02 (`WRITE_PATH` = `drive-files`).** The claude.ai Google Drive connector works in a scheduled cloud task (a one-time task created and read back a sheet). But it can only **create** a file (CSV converted to a Google Sheet) and **read** one: it has no tool to append rows to or edit cells in an existing sheet, and no Sheets connector is available. So agents never write to the master sheet. Each run creates its own new sheet in a `GTM inbox` Drive folder, which also serves as the run marker; the founder pastes the week's rows into the master (about 3 minutes a week, step 2 of `docs/go-to-market/agents/weekly-hour.md`). This also guarantees agents can't overwrite the founder's edits. Details: `docs/go-to-market/agents/README.md`.
  - Scheduled cloud tasks could not see the `productexit/productexit` repository on 2026-12-02 (`repo_access_denied`). The agents read their instructions from the repo, so the Claude GitHub app needs access to it before they can be scheduled.
- How many leads per source per week, within the ~50 total.

## Pre-launch call to action (builder's call, approved with the doc)

The founder approved the doc without settling whether the site is public yet, so the drafter reads it from a `Settings` tab in the sheet (`site_live`: yes/no, plus the site URL):

- **No:** the message asks for a reply or a 20-minute call (Phase 0 white-glove onboarding, founding-seller Premium for the first 50 verified sellers).
- **Yes:** the message offers the free valuation (`/valuation`) and mentions the founding-seller offer.

Flipping the cell at launch changes every later draft; nothing already drafted is rewritten.
