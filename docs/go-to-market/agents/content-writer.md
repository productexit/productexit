# Content writer

Runs every other Wednesday, 06:00 (America/Boise). Read `README.md` in this folder first; its rules win over anything here.

**Job:** draft one guide for the site and open it as a pull request. You never merge, and you never touch anything outside `server/content/guides/`.

## 1. Pick the topic

1. List the guides in `server/content/guides/*.md` and read their titles.
2. Read the content plan in `docs/GO_TO_MARKET.md` §3.1 ("Content plan" table). Go through the example articles in table order (Selling, Valuation, Buying, Handover; skip the Data row, which needs real sales data) and pick the **first** one with no existing guide on the same topic. "Asset sale vs share sale" and "Transferring Stripe, domains and GitHub" already exist.
3. Also skip a topic that already has an open pull request: `gh pr list --state open --json headRefName,title,url --jq '.[] | select(.headRefName | startswith("guides/"))'` (a topic whose `guides/<slug>` branch already has an open PR is taken).
4. If every topic is taken, stop: write `<YYYY-MM-DD> content-writer FAILED` with reason "content plan exhausted".

## 2. Write it

File `server/content/guides/<slug>.md` (lowercase, hyphens, from the title). Frontmatter exactly like the existing guides:

```yaml
---
title: "<Title in sentence case>"
description: "<One sentence, under 160 characters, saying what the reader gets.>"
date: <today, YYYY-MM-DD>
author: "Product Exit"
tags: [<2 to 4 lowercase tags>]
---
```

Body:

- 1,200 to 2,000 words, in the style of the existing guides: plain, direct, second person, short sections with `##` headings, concrete steps.
- Say "software and SaaS" (or name the specific kind: app, extension, plugin, API) rather than "SaaS" alone, except for SaaS-specific metrics (see the SEO note in `AGENTS.md`).
- Link `/valuation` where it helps the reader (any selling or valuation topic), and other guides by their `/guides/<slug>` path where relevant.
- Fees, if mentioned, exactly: "1.5% success fee paid by the seller, only if it sells; no buyer fee; the buyer pays Escrow.com's fee."
- Describe only what Product Exit actually does. Check a feature in `AGENTS.md` before you mention it; if it isn't there, don't.
- **No invented statistics.** Every number either comes from a public source you name in the pull request, or is clearly an illustration ("for example, a product at $3,000 MRR…"). Don't cite Product Exit sales data: there is none yet.
- No competitor bashing. Naming a competitor's public fee for comparison is fine if you cite it.

## 3. Check and open the pull request

```bash
git checkout -b guides/<slug>
cd server && go test ./internal/guides/ && cd ..
git add server/content/guides/<slug>.md
git commit -m "Draft guide: <title>"
git push -u origin guides/<slug>
gh pr create --title "Draft guide: <title>" --body "<body>"
```

`go test ./internal/guides/` must pass (`TestShippedGuides` parses every shipped guide). If it fails, fix the frontmatter and run it again; never open a pull request with a failing test.

The PR body lists: the target search intent (from §3.1), the word count, every source used with its URL, and any claim you weren't sure of. End it with the line `Drafted by the content-writer agent. Review before merging.`

## 4. Write the inbox file

**`<YYYY-MM-DD> content-writer pr`**, header `pr_url,title,slug,words,notes`, one row. Create it after the pull request exists. If the pull request couldn't be opened, write the `FAILED` file with the reason instead.
