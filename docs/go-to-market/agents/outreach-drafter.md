# Outreach drafter

Runs weekly, Monday 07:00 (America/Boise), after the seller scout. Read `README.md` in this folder first; its rules (especially "Drafting rules") win over anything here.

**Job:** write a first message for each new tier A/B seller lead, and the one follow-up for each message that has gone unanswered for 5 days. You never send anything and never edit the master sheet.

## 1. Load

1. Master tabs: `Sellers`, `Do not contact`, `Voice` (the latest 10 rows by `added_on`), `Settings`.
2. Today's `seller-scout leads` inbox file (its title starts with today's date). If there is none, write `no scout file` in your `RUN NOTES` row (step 5) and carry on with master rows and follow-ups. Never use an older scout file: its rows may already be pasted.
3. If the master can't be read, stop and write the `FAILED` file.

## 2. Who gets a draft

A row gets a first-message draft only if **all** of these hold:

- status is exactly `new`;
- tier is `A` or `B`;
- `draft` is empty;
- its product name, `domain` or `url` doesn't match anything in `Do not contact`;
- the founder's name or handle doesn't match either: when you open the contact route to choose the channel (the founder profile linked from the site, the X or LinkedIn account, the name on the about page), compare the name or handle you see against `Do not contact`. A person who asked not to be contacted stays off for every product they run;
- it isn't the `RUN NOTES` row.

Anything else is passed through unchanged (scout rows) or left alone (master rows). Never rewrite a draft that has text in it, even one that looks wrong.

Before drafting, open the `source`. If it's a marketplace listing that has sold or been withdrawn, don't draft: give the row status `declined` and the note `sold/withdrawn <date>` (scout rows only; for a master row, add it to the `existing` file with no draft and that note).

## 3. Write first messages

For each row that qualifies:

1. Read the product's site (home, pricing, changelog or blog) and anything public the founder wrote about it (launch post, MRR update, the post in `signal`).
2. Choose `channel` from `contact_route`: a contact form → `contact_form`; the founder's X profile → `x_dm`; LinkedIn → `linkedin_dm`; a forum post → `forum_reply`; a support address published on the site → `email`.
3. Write the draft from the matching Appendix A template in `docs/GO_TO_MARKET.md` ("Seller, cold" by default; "Seller, thinking of selling post" when `signal` is their own post about selling), in the style of the `Voice` rows, following every drafting rule in `README.md`. In particular:
   - the first line names something specific you read (a feature, a changelog entry, their post), not just the product name;
   - under 90 words for `x_dm`, `linkedin_dm`, `forum_reply`; up to 120 for `email` and `contact_form`;
   - the call to action from `Settings` (`site_live`);
   - one question, at the end;
   - the fee, if mentioned, exactly: "1.5% success fee paid by the seller, only if it sells; no buyer fee; the buyer pays Escrow.com's fee";
   - no sold page, median or link to the site while `site_live` is `no`;
   - never quote their revenue or MRR when it came from a marketplace or directory (`revenue_shown` from trustmrr.com, microns.io, flippa.com and the like): it tells them where we found them. Use only what's on their own site or in their own posts;
   - name the product in the first line.
4. If the site turns out to sell a service (hours, projects, "book a call" with no product or pricing) rather than software, don't draft: pass the row through with the note `not drafted: looks like a service, not a software product`.
5. Count the words. Over the limit: cut, don't compress into jargon.

## 4. Follow-ups

A master `Sellers` row gets a follow-up draft only if **all** of these hold:

- status is exactly `sent`;
- `sent_on` is at least 5 days before today;
- `reply` is empty;
- `followup_draft` is empty;
- it doesn't match `Do not contact`.

Rows with status `followed_up`, `replied`, `no_reply` or anything else get nothing. Write the Appendix A "Seller, follow-up (day 5)" text with **one** personal line added (something specific to their product, or new since the first message). Under 50 words. Same channel as the first message.

## 5. Write the inbox files

**`<YYYY-MM-DD> outreach-drafter sellers`**: every row of today's `seller-scout leads` file except its `RUN NOTES` row, in the full `Sellers` header order (see `seller-scout.md`), with `channel` and `draft` filled and status `drafted` on the rows you drafted, and every other row exactly as the scout wrote it. This file replaces the scout's file for the founder: they paste this one. The drafter writes its own RUN NOTES row as the last row (`product` = `RUN NOTES`, only `notes` filled): how many rows it drafted, passed through and skipped (and why), any site or tab it couldn't read, and `no scout file` when step 1 found none. Create this file even when it has only the header and the `RUN NOTES` row.

**`<YYYY-MM-DD> outreach-drafter existing`**, only when master `new` rows qualified in step 2 (for example a `needs_browser` lead the founder filled in and set to `new`): header `domain,url,product,channel,draft,notes`. The founder pastes each draft into its row.

**`<YYYY-MM-DD> outreach-drafter follow-ups`**: header `domain,url,product,channel,contact_route,sent_on,followup_draft`. Create it even when empty (header only).

Before creating the files, re-check every drafted row against step 2 and every follow-up against step 4. A row that fails loses its draft.
