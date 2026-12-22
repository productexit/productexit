# Go-to-market agents: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Five scheduled Claude Code cloud agents research and draft go-to-market work into a private Google Sheet, so the founder's one to two hours a week go to approving and sending.

**Architecture:** Each agent's instructions are a markdown file in `docs/go-to-market/agents/`, sharing one rules file. A Claude Code scheduled cloud task runs each one, reads the rules and its own file from the repo, and writes to the founder's Google Sheet through the Google Drive connector (or a CSV fallback, decided in Task 1). No product code changes, except guides the content writer adds by pull request.

**Tech Stack:** Claude Code scheduled cloud tasks (`schedule` skill), Google Drive/Sheets connector (`google-workspace` skill), markdown, `gh` for pull requests, Go tests for guides (`server/internal/guides`).

**Spec:** `docs/superpowers/specs/2026-12-02-gtm-agents-design.md`

## Global Constraints

- Nothing is ever sent to a person by an agent. Agents only write to the sheet or open a pull request.
- No personal data in the repo. The sheet's id/URL lives only in the scheduled task's prompt, never in a committed file.
- Outreach rules: `docs/go-to-market/sellers.md` §4, verbatim in force (own product's channels only, one message + one follow-up, source recorded, delete on request, re-check the listing is live).
- Fees stated exactly: "1.5% success fee paid by the seller, only if it sells; no buyer fee; the buyer pays Escrow.com's fee." Read them from `platform_settings` wording in `docs/GO_TO_MARKET.md` §1 if they ever change.
- Tiers A/B/C/X as in `sellers.md` §2. Tier C and X rows get status `parked` and no draft.
- Blocked sources (Indie Hackers, Reddit, saasforsale.com): record as `needs_browser` with URL and reason; never work around the block.
- Agents append rows and fill **empty** agent-owned cells only (`draft`, `follow-up draft`, research fields). Never edit `status` beyond the transitions listed in Task 2, nor `reply`, `notes`, `sent date`, or any founder-edited cell.
- De-duplicate sellers on the product's root domain (URL when there's no domain); buyers on the post URL.
- DM drafts under 90 words; first line specific to the person's product or post; one question at the end; no flattery filler; never claim a sale, number or feature that isn't real; never mention a competitor listing as where we found them.
- Pre-launch call to action comes from the sheet's `Settings` tab (`site_live`): `no` → ask for a reply or a 20-minute call and mention founding-seller Premium (first 50 verified sellers); `yes` → offer the free valuation at `<site URL>/valuation` and mention the founding-seller offer.

## Review Focus

1. **A lead already in the sheet under a different URL** (www vs. bare domain, a marketplace listing vs. the product site) → treated as the same product, not added twice. Pinned in Task 3's dry run.
2. **A row the founder edited or set to `do_not_contact`, or a name on the `Do not contact` tab** → the drafter never drafts or overwrites it. Pinned in Task 4's dry run.
3. **A follow-up for a row that already got a reply or a follow-up** → none drafted; only `sent` rows past 5 days with an empty `reply` and no `followed_up`. Pinned in Task 4.
4. **A lead whose marketplace listing has sold or been withdrawn** → the scout marks it `declined` with a note instead of leaving it for drafting. Pinned in Task 3.
5. **A connector or source failure mid-run** (sheet unreachable, site down) → the agent writes nothing partial it can't finish, and the weekly brief reports the failed run rather than a quiet empty week. Pinned in Task 7.

---

### Task 1: Prove a scheduled cloud task can write to Google Sheets

**Files:**
- Modify: `docs/superpowers/specs/2026-12-02-gtm-agents-design.md` ("Left to the builder", the "Verify first" bullet)

**Interfaces:**
- Produces: `WRITE_PATH` = `connector` or `csv`, recorded in the spec. Every later task writes rows the way this decides.

- [ ] **Step 1:** The founder connects Google Drive in Claude (claude.ai connector settings); confirm with `mcp__claude_ai_Google_Drive__authenticate` if needed.
- [ ] **Step 2:** Create a throwaway sheet `pe-connector-test` in the founder's Drive (google-workspace skill).
- [ ] **Step 3:** Using the `schedule` skill, create a **one-time** cloud task that appends the row `ok, <timestamp>` to `pe-connector-test`.
- [ ] **Step 4:** Check the sheet. Expected: the row is there. If it isn't (no connector in cloud tasks, or read-only), test the fallback: the task writes `gtm-out/<date>-<agent>.csv` to a private location the founder can reach (a private gist or the founder's Drive via upload). Pick the first that works.
- [ ] **Step 5:** Record the result and the mechanism in the spec, delete the test sheet and the one-time task, and commit:

```bash
git add docs/superpowers/specs/2026-12-02-gtm-agents-design.md
git commit -m "Record how GTM agents reach the sheet"
```

### Task 2: The sheet and the shared rules

**Files:**
- Create: `docs/go-to-market/agents/README.md` (shared rules every agent reads first)
- Create: `docs/go-to-market/agents/weekly-hour.md` (the founder's checklist, from the spec's "The founder's weekly hour")

**Interfaces:**
- Produces: the sheet **"Product Exit GTM queue"** with tabs and exact column headers below; the status vocabulary; `README.md` as the rules file.

Tabs and headers (row 1, in this order):

| Tab | Columns |
|---|---|
| `Sellers` | `product`, `url`, `domain`, `source`, `tier`, `revenue_shown`, `seen_on`, `signal`, `contact_route`, `channel`, `draft`, `followup_draft`, `status`, `sent_on`, `followup_due`, `reply`, `call_booked`, `listed`, `notes`, `added_by`, `added_on` |
| `Buyers` | `who`, `post_url`, `source`, `looking_for`, `budget_shown`, `seen_on`, `draft`, `status`, `sent_on`, `reply`, `notes`, `added_by`, `added_on` |
| `Do not contact` | `who_or_domain`, `reason`, `added_on` |
| `Voice` | `draft`, `sent_version`, `channel`, `added_on` |
| `Brief` | `week_of`, `waiting_approval`, `sent_last_week`, `replies`, `calls`, `listed`, `failed_runs`, `one_thing`, `notes` |
| `Settings` | `key`, `value` with rows `site_live` = `no`, `site_url` = (blank) |

Status values (data validation list on `status`): `new`, `needs_browser`, `parked`, `drafted`, `approved`, `sent`, `followed_up`, `replied`, `no_reply`, `call`, `listed`, `declined`, `do_not_contact`. Agent-allowed transitions: scout → `new` / `needs_browser` / `parked` / (`new`→`declined` for sold or withdrawn); drafter → `new`→`drafted`, and fills `followup_draft` without changing status; buyer scout → `drafted` / `needs_browser` on rows it adds. Everything else is the founder's.

- [ ] **Step 1:** Create the sheet with the tabs, headers, `tier` validation (`A,B,C,X`), `status` validation, and frozen header rows (google-workspace skill). Share with nobody.
- [ ] **Step 2:** Write `README.md`: the Global Constraints above, the column meanings, the allowed transitions, the dedupe rule, how to read `Settings`, and the `WRITE_PATH` from Task 1. Link `sellers.md` §2, §4, §5 and `GO_TO_MARKET.md` Appendix A rather than copying them.
- [ ] **Step 3:** Write `weekly-hour.md` (5 steps from the spec, with the sheet name, not its URL).
- [ ] **Step 4:** Check: `grep -rnE 'docs.google.com|@[a-z0-9-]+\.[a-z]' docs/go-to-market/agents/` prints nothing.
- [ ] **Step 5:** Commit `docs/go-to-market/agents/`.

### Task 3: Seller scout

**Files:**
- Create: `docs/go-to-market/agents/seller-scout.md`

**Interfaces:**
- Consumes: `README.md`, `Sellers` and `Do not contact` tabs.
- Produces: `Sellers` rows with `added_by = seller-scout`, status `new` / `needs_browser` / `parked`.

- [ ] **Step 1:** Write the instructions: work `sellers.md` §5 sources in order (5.1 revenue directories → 5.2 app stores/plugins → 5.3 public social signals → 5.4 old listings) until ~50 new rows; cap 20 per source per run; seed the first run from the 33 tier A/B leads in `sellers.md` §3. Normalise `domain` (lowercase, strip `www.`, scheme and path) before dedupe. Re-check existing `new` rows that came from a marketplace listing and set `declined` + note "sold/withdrawn <date>" when the listing is gone.
- [ ] **Step 2: Dry run** (run the agent once by hand in a session against the real sheet, sources 5.1 only, cap 10). Acceptance, all must hold:
  - ≥ 8 rows added; every row has `source`, `tier`, `signal`, `contact_route`, `seen_on`.
  - No `contact_route` contains an email address or a competitor's messaging link.
  - Pre-add a row for `example-product.com` by hand, and include `https://www.example-product.com/pricing` in the agent's input list: no second row appears.
  - Mark one seeded marketplace lead's listing as gone (pick one that has sold, or point the row at a 404 URL): it ends `declined` with the note.
- [ ] **Step 3:** Fix the instructions until the dry run passes; delete the test rows.
- [ ] **Step 4:** Commit.

### Task 4: Outreach drafter

**Files:**
- Create: `docs/go-to-market/agents/outreach-drafter.md`

**Interfaces:**
- Consumes: `README.md`; `Sellers` rows in `new` (tier A/B); `sent` rows; `Voice` (latest 10 rows); `Settings`.
- Produces: `draft` + `channel` and status `drafted`; `followup_draft` for due follow-ups.

- [ ] **Step 1:** Write the instructions: skip any row whose product, domain or person matches `Do not contact`, or whose status isn't exactly `new`, or whose `draft` is non-empty. Read the product's site and the founder's public posts; draft per Global Constraints and Appendix A; match the `Voice` examples. Follow-ups: only rows with status `sent`, `sent_on` ≥ 5 days ago, empty `reply`, empty `followup_draft`; use the Appendix A follow-up, personalised in one line.
- [ ] **Step 2: Dry run** on 5 seeded rows plus these planted rows. Acceptance:
  - The 5 get drafts; each is under 90 words for DM channels, opens with something specific to that product, states the fee exactly, ends with one question, and uses the `site_live = no` call to action.
  - A row with status `do_not_contact`, a row whose domain is on the `Do not contact` tab, and a `new` row with a founder-written `draft` are all untouched.
  - A `sent` row 6 days old with empty `reply` gets a `followup_draft`; a `sent` row with a `reply`, and one already `followed_up`, get nothing.
  - Flip `site_live` to `yes` with a `site_url`, draft one more row: it offers `<site_url>/valuation`. Flip back.
- [ ] **Step 3:** The founder reads the 5 drafts and says whether they'd send them with light edits. If not, revise and repeat (this is the real test). Paste their edits into `Voice`.
- [ ] **Step 4:** Commit.

### Task 5: Buyer scout

**Files:**
- Create: `docs/go-to-market/agents/buyer-scout.md`

**Interfaces:**
- Consumes: `README.md`, `Buyers`, `Do not contact`, `Settings`.
- Produces: `Buyers` rows with `added_by = buyer-scout`, a drafted reply, status `drafted` (or `needs_browser`).

- [ ] **Step 1:** Write the instructions: public "looking to acquire / buy a SaaS / micro-SaaS" posts from the last 30 days on X, LinkedIn, Indie Hackers (→ `needs_browser`) and publicly readable acquisition communities; seed with the two buyers in `sellers.md` §3.6; dedupe on `post_url`; draft from the Appendix A buyer template, referring to what they said they want. With `site_live = no`, the reply offers early access to the weekly list instead of a link.
- [ ] **Step 2: Dry run** (cap 10). Acceptance: every row has `post_url`, `looking_for`, `seen_on`; no post older than 30 days; drafts follow the Global Constraints; re-running adds no duplicates.
- [ ] **Step 3:** Commit.

### Task 6: Content writer

**Files:**
- Create: `docs/go-to-market/agents/content-writer.md`
- Output each run: `server/content/guides/<slug>.md` on branch `guides/<slug>`, as a pull request.

**Interfaces:**
- Consumes: `GO_TO_MARKET.md` §3.1 content plan, existing `server/content/guides/*.md` (frontmatter format: `title`, `description`, `date`, `author: "Product Exit"`, optional `tags`).
- Produces: one open PR per run; never merges.

- [ ] **Step 1:** Write the instructions: pick the first §3.1 article whose topic has no existing guide; write 1,200–2,000 words in the style of existing guides; link `/valuation` where it fits; state fees exactly; no invented statistics (cite sources or say none); say "software and SaaS" per AGENTS.md SEO note; run `cd server && go test ./internal/guides/` before opening the PR; open it with `gh pr create`, body listing sources.
- [ ] **Step 2: Dry run** once. Expected: `go test ./internal/guides/` passes (`TestShippedGuides` covers the new file) and a PR is open.
- [ ] **Step 3:** The founder reviews the PR; merge or close. Commit the instructions.

### Task 7: Weekly brief

**Files:**
- Create: `docs/go-to-market/agents/weekly-brief.md`

**Interfaces:**
- Consumes: all tabs; each agent writes a run marker.
- Produces: one `Brief` row per week.

Run marker (add to `README.md` in this task): every agent, as its last action, appends a row to a new `Runs` tab with columns `agent`, `ran_at`, `result` (`ok` / `failed: <reason>`), `rows_written`. If the sheet itself is unreachable, the agent's run produces no marker, which the brief reports as a missing run.

- [ ] **Step 1:** Add the `Runs` tab and the run-marker rule to `README.md`; add the marker step to Tasks 3–6's instruction files.
- [ ] **Step 2:** Write `weekly-brief.md`: count rows in `drafted` (waiting approval), `sent_on` last 7 days, `reply` filled last 7 days, `call_booked`, `listed`; read `Runs` for the past 7 days and put any agent with no `ok` run, or a `failed` run, into `failed_runs`; pick `one_thing` (the funnel step with the biggest drop); open PRs from the content writer.
- [ ] **Step 3: Dry run.** Plant a `Runs` row `buyer-scout, failed: sheet timeout` and no run for `content-writer`. Expected: both named in `failed_runs`; counts match a manual count of the sheet.
- [ ] **Step 4:** Commit.

### Task 8: Schedule everything

**Files:**
- Modify: `docs/go-to-market/agents/README.md` (a "Schedule" section: agent, cron, timezone; no sheet URL)

**Interfaces:**
- Consumes: Tasks 1–7.

- [ ] **Step 1:** With the `schedule` skill, create cloud tasks in the founder's timezone. Each prompt: "Read `docs/go-to-market/agents/README.md` and `docs/go-to-market/agents/<name>.md` in this repo and do one run. The sheet is <sheet id>." Schedule: seller scout Mon 05:00; outreach drafter Mon 07:00; buyer scout Mon 07:30; weekly brief Mon 08:30; content writer every other Wed 06:00.
- [ ] **Step 2:** Trigger each once manually; check the `Runs` tab shows five `ok` rows.
- [ ] **Step 3:** Record the schedule in `README.md`, commit, and point the founder to `weekly-hour.md`.
