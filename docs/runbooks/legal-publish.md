# Runbook: publishing a legal document version

## When to use

Publishing a new version of the Terms of Service, Privacy Policy, Acceptable Use
Policy, Cookie Policy or Fees page from `/admin/legal`. First use: the counsel
versions before launch (launch items L-1, L-7, L-8, L-9 in `docs/launch.md`).

A published version **can never be edited or deleted** (a database trigger
refuses it), and every acceptance points at it. There is no staging: rehearse on
the production droplet before its go-live reset (`docs/DEPLOYMENT.md`), which
wipes the rehearsal's versions, and read every step before you start.

## How it works

- Rows live in `legal_documents`, one per kind and version. There is at most one
  **draft** per kind; saving replaces it. Migrations ship the drafts (056, then
  076 and 095 for Terms, Privacy and AUP, 098, 100 and 103 for Privacy again, 078 for the Cookie Policy, 087 for Fees) with
  `effective_at` set to "when the migration ran + 30 days" and
  `requires_reacceptance` off. **Both are placeholders: set the date and the box
  yourself before publishing** (see "Before launch" below).
- A version is **in force** once published and `effective_at <= now()` (database
  clock). Before that, the legal page shows it as "upcoming" with a "Read it now"
  link, and signup still uses the version in force.
- `LegalService.Publish` (`server/internal/service/legal.go`) refuses:
  - a body with an all-capitals bracketed blank such as `[COMPANY LEGAL NAME]`
    or `[EFFECTIVE DATE]`, a `{{placeholder}}` that `legalPlaceholders` doesn't
    know, or the `> **DRAFT FOR LEGAL REVIEW...` note still at the top
    (`409 LEGAL_HAS_PLACEHOLDERS`; the message and `error.missing` list each one);
  - `requires_reacceptance` with `effective_at` less than **14 days** from the
    moment you click Publish (`400 VALIDATION_FAILED`). This applies in every
    environment. There is no override.
- With `requires_reacceptance` on, the same transaction queues a `terms_updated`
  email and a bell notification for **every account that is not suspended**
  (`repos.QueueTermsUpdated`), and audits `legal.published` and
  `legal.notice_queued` (with the recipient count). The email is `Always` (no
  preference turns it off) and goes out through the outbox at about 400 a minute.
- Once that version is in force, anyone who hasn't accepted it gets
  `403 TERMS_REACCEPTANCE_REQUIRED` from every market action (offer, bid,
  message, NDA, publish, accept, escrow, signing: they all call
  `requireVerifiedEmail`), and the SPA shows the blocking "We've updated our
  terms" dialog (`ReacceptanceHost`, from `GET /me/legal/pending`). Browsing,
  Studio drafts and profile edits stay open. Accepting writes
  `legal_acceptances` and `legal.accepted` to the audit log.
- Signup must send the versions **in force** for Terms and Privacy
  (`acceptedTermsVersion`/`acceptedPrivacyVersion`), or it gets
  `400 TERMS_NOT_ACCEPTED`. Those two kinds only.

### Which kinds take `requires_reacceptance`

| Kind | Re-acceptance? | Notes |
|---|---|---|
| Terms of Service | Yes, when there are real accounts that accepted an earlier version (see "Before launch" below) | 14-day notice, email, gate. |
| Privacy Policy | Same as Terms | Same. |
| Acceptable Use | **No** | The admin screen doesn't offer the box. The API would accept the flag, but `PendingLegalFor` only ever gates Terms and Privacy, so it would email everyone and impose the 14 days without asking anyone to accept. The Terms incorporate the AUP, so a material AUP change is a Terms change. |
| Cookie Policy | **No** | Same as AUP. If counsel decides the `ref` cookie needs consent (L-7), that is a consent banner, not re-acceptance. |
| Fees | **No** | Same as AUP. The `{{placeholders}}` are filled from live settings at read time, so a price or fee change shows at once without a new version. Give notice of fee rises some other way if counsel requires it. |

Publishing a version of Terms and a version of Privacy with re-acceptance sends
**two** emails to each person (one per document). The dialog lists both.

### Before launch: is re-acceptance needed at all?

Re-acceptance exists to bind people who agreed to an earlier version. Run this in
the target environment on the day you publish:

```sql
-- Real, live accounts (not staff, not deleted, not the demo seed).
SELECT count(*) FROM users
WHERE suspended_at IS NULL AND deleted_at IS NULL
  AND platform_role = 'user'
  AND email NOT LIKE '%@productexit.invalid';
```

- **0** (production before launch, or production not deployed yet): publish the
  counsel Terms and Privacy **without** re-acceptance, effective immediately or
  at the launch moment. No 14-day rule, no emails, nobody gated. Every signup
  from then on accepts the counsel version. Staff accounts that accepted the
  placeholder are not asked again; that's fine for staff.
- **More than 0** (a soft launch, invited waitlist users, a beta): use
  re-acceptance and plan the 14 days. Waitlist entries (`waitlist_signups`) are
  not accounts: they accept whatever is in force when they sign up, and get no
  notice email.
- When in doubt, use re-acceptance. It costs only the 14 days, if you plan for
  them.

## Choosing `effective_at`

- The admin screen's "Takes effect" field is in **your browser's local time**.
  The notice email prints the date in **UTC** ("takes effect on January 11, 2027"),
  and the legal page prints it in the reader's local time. Pick **12:00 UTC**:
  that is the same calendar date from UTC-11 to UTC+11, so the email, the page
  and the date typed in the text (the Privacy draft has `Effective date:
  [EFFECTIVE DATE]`) all agree. Convert to local time when you type it
  (12:00 UTC = 04:00 PST = 13:00 CET in winter).
- The counsel versions must be **in force before signups open**, or the first
  signups accept the placeholder and (with re-acceptance) are asked again on
  day one. So the effective date is the day **before** launch.
- With re-acceptance, the 14 days count from the click on Publish, so the
  publish deadline is effective date minus 14 days. Leave two days of slack.
- Anyone who signs up between publish and the effective date accepts the old
  version and gets the dialog at the effective date, without the notice email
  (it went to the accounts that existed at publish). Another reason to keep
  that window to the 14 days and not much more.

### Worked example (launch on Tuesday 12 January 2027)

| Date (2026-27) | Step |
|---|---|
| Wed 16 Dec | **Counsel sign-off deadline** for Terms, Privacy, AUP, Cookie Policy and fees text. No `[BRACKETS]` left; draft notes removed. |
| Thu 17 Dec | Load the final texts as drafts on the **droplet** (pre-launch, test data only). Rehearse every step below (re-acceptance on, effective 11 Jan 12:00 UTC). Fix and re-save drafts as needed. Record the date in the launch log. |
| Mon 11 Jan | **Go-live reset** (`DEPLOYMENT.md`): the database is empty, so the account count is 0. Load the drafts, re-read the fees page against live prices and settings, and publish each with an effective time a few minutes later and **no re-acceptance**. The 14-day rule doesn't apply. Do the "After the effective date" checks. |
| Tue 12 Jan | Launch. |

This works because the reset leaves no accounts. If real accounts ever exist
when you publish (any later version, or a launch without the reset), re-acceptance
applies: set the effective date and publish at least 14 days before it, as
described below.

## Steps

Before launch, do the whole procedure on the droplet with the exact texts; the
go-live reset then removes the rehearsal, and you repeat it for real on the
empty database. After launch there is no rehearsal environment: rehearse on your
laptop (`make dev`), and remember a production publish is permanent.

### 1. Prepare the text

1. Get the final text from counsel as Markdown, one file per document.
2. Search it for anything that must not go live:
   - Every `[`. The publish guard catches all-capitals blanks of three or more
     characters (`[COMPANY LEGAL NAME]`, `[TBD]`), but **not mixed case**
     (`[Company name]`), single letters (`[X]`) or a counsel comment in
     brackets. Read every bracket.
   - `DRAFT`, `NOT IN FORCE`, `TODO`, `TBC`, `placeholder`, `lorem`. The guard
     catches the draft note only in its original form (a quote line starting
     `**DRAFT`), not a rewritten one.
   - The company's legal name, address and governing law match L-3's deal
     templates and the other documents.
   - The effective date in the text equals the date you'll set (12:00 UTC).
3. For the fees text (and the Terms, which use the fee placeholders too), keep
   every `{{placeholder}}`. A misspelt name is refused at publish; the list is
   `legalPlaceholders` in `server/internal/service/legal_fees.go`.

### 2. Save the draft

1. Sign in as an admin with two-factor on and open `/admin/legal`.
2. For each kind: paste the text over the draft, set **Takes effect** (local
   time for 12:00 UTC), set **Everyone must accept it again** for Terms and
   Privacy according to the account count (the migration drafts ship it
   unticked), and **Save draft**. The box is not shown for the other kinds;
   the editor keeps whatever the draft already had, invisibly. Check with
   `SELECT kind FROM legal_documents WHERE published_at IS NULL AND
   requires_reacceptance AND kind NOT IN ('terms', 'privacy')`; for any row,
   copy the text, discard the draft and save it again.
3. **Preview** each one. For Fees, the preview shows the rendered values (save
   first, the preview of unsaved edits shows raw placeholders).

### 3. Check the Fees page against what is charged

The fees text is rendered from live data at read time. With the draft saved and
previewed, compare it line by line with:

- Admin -> Settings and `platform_settings`: `success_fee_bps`,
  `escrow_fee_payer`, `listing_plans` (`feeBps`, `homepageDays`),
  `billing_automatic_tax`, `seller_note_fee_billing`, `broker_fee_invoicing`,
  `early_access_hours`, `free_saved_search_limit`, `free_watchlist_limit`,
  `billing_grace_days`, `referral_hold_days`.
- `/admin/billing/catalog`: every product the page mentions is **active and
  synced** (a Stripe price id). An unsynced product shows "Not on sale at the
  moment", so sync the live catalog **before** you read the page. Team seats
  appear only with a `buyer_pro_seat` add-on (L-8, F-29).
- No `{{` left in the rendered page.

### 4. Publish

1. Publish **Acceptable Use, Cookie Policy and Fees** first (no re-acceptance).
   They can take effect at once or on the effective date.
2. Publish **Privacy**, then **Terms**. If you get:
   - `LEGAL_HAS_PLACEHOLDERS`: fix each listed item (blank, unknown
     placeholder, draft note), save, publish again.
   - "must take effect at least 14 days from now": the date is too close. Move
     it, or (if the account count was 0) untick re-acceptance.
3. Each published version appears under "Published versions" with
   "asked for re-acceptance" where applicable.

### 5. Check the notice went out (re-acceptance only)

```sql
-- Recipients queued and the audit counts for this publish.
SELECT action, data FROM audit_log
WHERE action IN ('legal.published', 'legal.notice_queued') AND created_at > now() - interval '1 hour'
ORDER BY created_at;

-- Progress of the notice emails. Re-run until nothing is pending.
SELECT status, count(*) FROM email_outbox
WHERE template_key = 'terms_updated' AND created_at > now() - interval '1 day'
GROUP BY status;
```

- `recipients` in `legal.notice_queued` should equal the number of accounts that
  are not suspended.
- Expect `sent`, plus a few `skipped` (suppressed addresses). `pending` that
  doesn't move means SMTP isn't configured or the sender is down: see
  [outbox-backlog.md](outbox-backlog.md). Requeue `failed` rows from
  `/admin/emails` (template "Legal update").
- Deleted (anonymised) accounts are currently queued too and fail against their
  `@productexit.invalid` placeholder address; ignore those `failed` rows (see
  the L-9 notes in `docs/launch.md`).
- Open `/legal/terms` and `/legal/privacy` signed out: the old version is shown
  with "Version N takes effect on ...". Follow "Read it now".

### 6. After the effective date

1. Signed out, open `/legal/terms` and `/legal/privacy`: the new version is
   current, with no "upcoming" banner.
2. Hard-reload `/signup` and create a test account: it succeeds, and
   `legal_acceptances` for it points at the new versions.
   (A signup form loaded **before** the switch gets "Accept the current Terms of
   Service and Privacy Policy" once; the legal list is cached for up to 10
   minutes in an open tab. A reload fixes it.)
3. With re-acceptance: sign in as an existing test account. The "We've updated
   our terms" dialog appears; making an offer before accepting returns
   `TERMS_REACCEPTANCE_REQUIRED`. Accept, and the action works.
4. Watch support for the first day: the dialog blocks market actions for
   everyone who hasn't accepted, including parties in the middle of a deal.
5. Record the dates in the launch log.

## If a mistake is published

Published rows are immutable. **Never** disable the trigger, edit a published
row, or edit a migration (checksums are enforced and the row is evidence of
what people agreed to).

- **Wrong text or a missed blank, not yet in force:** save a corrected draft
  (it becomes the next version) and publish it with the **same** effective date
  if it still allows 14 days, or a later one. The page shows the earliest
  upcoming version as "upcoming", so once both are in force the higher version
  wins. With re-acceptance the notice is sent again for the new version, and
  **the 14-day clock restarts** from the new publish. People who already
  accepted only the mistaken version are asked again.
  **If the mistaken version asked for re-acceptance, the corrected one must
  too:** the dialog asks for the highest in-force version that asks for it, so a
  correction without the flag would leave everyone being asked to accept the
  mistaken text.
- **Wrong effective date, not yet in force:** same: publish a corrected version.
  You can't move the date of the published one. If the mistaken version would
  come into force first, it will be in force (and gated) until the corrected one
  takes over.
- **Already in force:** publish a corrected version. If the error is material,
  use re-acceptance and the 14 days; if it is a typo, publish without it,
  effective at once.
- **Notice sent to the wrong people or with the wrong date:** there is no
  recall. Correct it with the corrected version's notice.
- Note the correction in the launch log or incident notes, with both version
  numbers.

## Verify (code)

The behaviour above is covered by `server/internal/service/legal_test.go` and
`legal_publish_test.go` (14-day rule, notice recipients, the switchover at the
effective date, the no-re-acceptance path, and that only Terms and Privacy
gate). Run them with `make test-server`.
