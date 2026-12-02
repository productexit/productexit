# Go-to-market agents: shared rules

Every agent reads this file first, then its own file in this folder. The design is `docs/superpowers/specs/2026-12-02-gtm-agents-design.md`.

The agents research and draft. **A person sends everything.** No agent ever sends a message, email, DM, comment or form to anyone. An agent only creates files in the founder's Google Drive (described below) or opens a pull request in this repo.

## Where the work goes

The founder's Google Drive holds a folder **`Product Exit GTM`** with:

- **`Product Exit GTM queue`**: the master sheet. The founder owns it and works in it. Agents **read** it and **never write to it**.
- **`GTM inbox`**: a subfolder. Every agent run creates new Google Sheets here (only the ones its own file names) and nothing else.

Why: the Google Drive connector can create a sheet and read one, but it can't add rows to or edit cells in an existing sheet (checked 2026-12-02). So agents never touch rows the founder has edited; they hand over new rows in a file, and the founder pastes them into the master.

### Writing an inbox file

Use the Google Drive connector's `create_file` with `contentMimeType: text/csv`, `textContent` = the CSV, and `parentId` = the `GTM inbox` folder's id (find it with `search_files`, query `title = 'GTM inbox' and mimeType = 'application/vnd.google-apps.folder' and trashed = false`). Drive converts it to a Google Sheet.

- **Title:** `<YYYY-MM-DD> <agent> <what>`, using the run's date in UTC, for example `2026-12-07 seller-scout leads`. The words after the agent name are given in each agent's file.
- **Columns:** the exact header row given in the agent's file, in that order. Quote every field (RFC 4180: wrap in double quotes, double any quote inside). Keep line breaks inside a quoted field only for drafts.
- **Each file once.** Build all rows first, then create each file once. If you can't finish the run, don't create a partial file: create the failure file instead (below).
- **Run marker.** The inbox file is the run marker: the weekly brief looks for one file per agent per week. A run that finds nothing still creates its file with the header row only, so "nothing found" and "didn't run" look different.
- **Failure file.** If a source fails but others worked, write the rows you have and list the failure in a `notes` row as the agent's file says. If the run can't produce its output at all (master sheet unreadable, every source down), create `<YYYY-MM-DD> <agent> FAILED` with one column `reason` and one row saying what failed. If Drive itself can't be reached, nothing can be written; the brief reports the missing file.

### Reading the master

Use `search_files` for `title = 'Product Exit GTM queue' and trashed = false`, then `read_file_content` on its id. Read the tabs you need. Also read the inbox files of the last 14 days (`search_files` with `'<inbox id>' in parents and createdTime > '<date>' and trashed = false`; every `search_files` query adds `trashed = false`, because Drive search returns trashed files otherwise): rows there may not be pasted into the master yet, and they count for de-duplication.

Master tabs (row 1 is the header):

| Tab | Columns |
|---|---|
| `Sellers` | `product`, `url`, `domain`, `source`, `tier`, `revenue_shown`, `seen_on`, `signal`, `contact_route`, `channel`, `draft`, `followup_draft`, `status`, `sent_on`, `followup_due`, `reply`, `call_booked`, `listed`, `notes`, `added_by`, `added_on` |
| `Buyers` | `who`, `post_url`, `source`, `looking_for`, `budget_shown`, `seen_on`, `draft`, `status`, `sent_on`, `reply`, `notes`, `added_by`, `added_on` |
| `Do not contact` | `who_or_domain`, `reason`, `added_on` |
| `Voice` | `draft`, `sent_version`, `channel`, `added_on` |
| `Brief` | `week_of`, `waiting_approval`, `sent_last_week`, `replies`, `calls`, `listed`, `failed_runs`, `one_thing`, `notes` |
| `Settings` | `key`, `value`: rows `site_live` (`yes`/`no`) and `site_url` |

Column meanings:

- `domain`: the product's root domain, lowercase, no scheme, no `www.`, no path (`https://www.Example.com/pricing` → `example.com`). On a shared host (`*.vercel.app`, `*.github.io`, `*.carrd.co` and the like) keep the full host, or every product on that host would look like one. Blank only when the product has no site of its own (then `url` is the key).
- `source`: where we found the lead, as a URL. Required for every row (GDPR, CAN-SPAM).
- `tier`: `A`, `B`, `C` or `X` per `docs/go-to-market/sellers.md` §2.
- `revenue_shown` and `seen_on`: the figure exactly as the page showed it, and the date we saw it (`YYYY-MM-DD`).
- `signal`: why we think they might sell, in one line.
- `contact_route`: **where** to reach the founder through their own product (for example "contact form at example.com/contact", "founder's X profile linked from example.com footer"). Never an email address, never a guessed address, never a competitor marketplace's messaging link.
- `channel`: what the draft is written for: `email`, `x_dm`, `linkedin_dm`, `contact_form`, `forum_reply`.
- `added_by`: the agent's name. `added_on`: the run date.

## Status

Values: `new`, `needs_browser`, `parked`, `drafted`, `approved`, `sent`, `followed_up`, `replied`, `no_reply`, `call`, `listed`, `declined`, `do_not_contact`.

Agents set a status **only on rows they create in their own inbox file**:

- Seller scout: `new`, `needs_browser`, `parked`. For an existing `new` row whose marketplace listing has sold or been withdrawn, it lists the row in its `changes` file with `declined` (the founder applies it).
- Outreach drafter: `drafted` on rows it hands over with a draft.
- Buyer scout: `drafted`, or `needs_browser`.

Everything else (`approved`, `sent`, `followed_up`, `replied`, `no_reply`, `call`, `listed`, `declined` on any other grounds, `do_not_contact`) is the founder's. Agents never treat a row as theirs to change once it is in the master.

## Rules every agent follows

1. **Nothing is sent by an agent.** See the top of this file.
2. **No personal data in this repo.** Never commit names, handles, addresses, sheet ids or sheet URLs. Those live only in Drive and in the scheduled task's prompt.
3. **Outreach rules** in `docs/go-to-market/sellers.md` §4 apply in full: the founder's own product's channels only; one message and one follow-up; the source recorded; anyone who asks is removed; re-check that a listing is still live before drafting for it.
4. **`Do not contact` first.** Read the tab at the start of every run. Skip any person, product, domain or post that matches it, whatever its status.
5. **De-duplicate.** Sellers by `domain` (by `url` when there's no domain); buyers by `post_url`. Check the master **and** the last 14 days of inbox files. A product already there is never added again, even under a different URL (a marketplace listing and the product's own site are the same product).
6. **Tiers** per `sellers.md` §2. Tier `C` and `X` rows get status `parked` and no draft.
7. **Blocked sources.** Indie Hackers (403), Reddit and saasforsale.com block automated reads. Record such a lead with status `needs_browser`, its URL, and the reason in `notes` (for example "Indie Hackers returns 403"). Never work around a block (no proxies, caches, mirrors or logins).
8. **Public data only.** No pages behind a login, no bought lists, no guessed email addresses.
9. **Fees, stated exactly:** "1.5% success fee paid by the seller, only if it sells; no buyer fee; the buyer pays Escrow.com's fee." If `docs/GO_TO_MARKET.md` §1 ("Business model") states different fees, stop and write a `FAILED` file saying the fee wording needs checking.

## Drafting rules (outreach drafter and buyer scout)

- Start from `docs/GO_TO_MARKET.md` Appendix A and match the latest 10 rows of the `Voice` tab (the versions the founder actually sent).
- First line is specific to that person's product or post: something you read on their site or in their post. A draft that only swaps in a product name is a failure.
- Under 90 words for `x_dm`, `linkedin_dm` and `forum_reply`. Email and contact forms may run to 120.
- No flattery filler ("love what you're building", "huge fan").
- State the fee exactly as in rule 9 when the draft mentions price.
- One question, at the end.
- Never claim a sale, a number, a buyer or a feature that isn't real. Product Exit has no sales yet: don't cite a sold page or a category median until `site_live` is `yes` and the page exists.
- Never say or hint that we found them on a competitor's listing.
- **Call to action**, from the `Settings` tab:
  - `site_live` = `no`: ask for a reply or a 20-minute call, and mention founding-seller Premium (free for the first 50 verified sellers).
  - `site_live` = `yes`: offer the free valuation at `<site_url>/valuation` and mention the founding-seller offer.
  - Missing or unreadable: treat as `no`.

## The agents

| Agent | File | Inbox file(s) |
|---|---|---|
| Seller scout | `seller-scout.md` | `<date> seller-scout leads`, `<date> seller-scout changes` (only when there are changes) |
| Outreach drafter | `outreach-drafter.md` | `<date> outreach-drafter sellers`, `<date> outreach-drafter follow-ups`, `<date> outreach-drafter existing` (only when master rows needed drafts) |
| Buyer scout | `buyer-scout.md` | `<date> buyer-scout buyers` |
| Content writer | `content-writer.md` | none: a pull request in this repo, plus `<date> content-writer pr` with the PR link |
| Weekly brief | `weekly-brief.md` | `<date> weekly-brief brief` |

The founder's side is `weekly-hour.md`.
