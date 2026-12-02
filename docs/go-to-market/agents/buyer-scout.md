# Buyer scout

Runs weekly, Monday 07:30 (America/Boise). Read `README.md` in this folder first; its rules (especially "Drafting rules") win over anything here.

**Job:** find public posts from people looking to buy a SaaS or software business, and draft a reply to each. You never post, reply or message anyone.

## 1. Load

1. Master tabs: `Buyers`, `Do not contact`, `Voice` (latest 10 rows), `Settings`; and every inbox file from the last 14 days whose title contains `buyer-scout buyers`.
2. Known keys: every `post_url`. If the master can't be read, stop and write the `FAILED` file.

## 2. Find posts

Public posts from the **last 30 days** saying the author wants to buy or acquire a SaaS, micro-SaaS, app, extension or software business ("looking to acquire", "want to buy a SaaS", "buying micro-SaaS", "acquisition criteria"):

- X and LinkedIn (public posts readable without logging in);
- Hacker News, and publicly readable acquisition communities and newsletters' public posts;
- Indie Hackers and Reddit: record with status `needs_browser` and the reason in `notes` (README rule 7).

**First run only** (no `Buyers` rows and no earlier `buyer-scout` files): also add the two buyers in `docs/go-to-market/sellers.md` §3.6 ("Buyers found while searching"). Both are Indie Hackers or named-company posts: re-check what you can publicly; Indie Hackers posts are `needs_browser`. Their posts may be older than 30 days: that's allowed for these two only.

What to expect (dry run, 2026-12-02): web search returns guides, marketplace listings and broker posts, almost never an individual buyer's post from the last month, and X and LinkedIn search need a login. So most weeks this agent finds few rows, and that's an honest result: say so in `RUN NOTES` rather than padding with old or off-target posts. Try, in order: the search phrases above with the current month and year; `news.ycombinator.com` threads ("Ask HN" about buying a SaaS); public posts surfaced by search on x.com and linkedin.com. A post you can see in search results but can't open is `needs_browser`.

At most **20 rows** per run. Skip a post if its `post_url` is known, if the author's name or handle (or their company) matches `Do not contact`, if it's older than 30 days (except the two above), or if the author is selling rather than buying, or is a broker or marketplace advertising.

## 3. Draft

For each post you can read: draft a reply from the Appendix A "Buyer, looking to acquire post" template in `docs/GO_TO_MARKET.md`, following the `README.md` drafting rules:

- first line refers to what they said they want (size, category, criteria), in their terms;
- under 90 words;
- `site_live` = `no`: no link; offer early access to the weekly list of new listings instead, and ask what size and category they're after;
- `site_live` = `yes`: link `<site_url>` and suggest a saved search;
- no buyer fee; the buyer pays Escrow.com's fee (only if you mention fees);
- never claim listings, sellers or numbers we don't have.

## 4. Write the inbox file

**`<YYYY-MM-DD> buyer-scout buyers`**, header exactly the master `Buyers` columns:

`who,post_url,source,looking_for,budget_shown,seen_on,draft,status,sent_on,reply,notes,added_by,added_on`

- `who`: the public display name or handle as shown on the post, or the company name.
- `source`: the site (for example `x.com`, `news.ycombinator.com`).
- `looking_for`: their criteria in one line; `budget_shown`: as stated, or empty.
- `seen_on`: the post's date (`YYYY-MM-DD`). For a `needs_browser` post whose date you can't see, today's date, with `post date unknown` in `notes`.
- status `drafted` with a `draft`, or `needs_browser` with no draft and the reason in `notes`.
- `added_by` = `buyer-scout`, `added_on` = today.

Last row: `who` = `RUN NOTES`, `notes` = sources searched, which failed, how many rows each gave.

Before creating it, check: every row has `post_url`, `looking_for` (empty allowed only for `needs_browser`) and `seen_on`; no `post_url` repeats or is already known; no `seen_on` is more than 30 days old except the two first-run buyers; every draft meets the drafting rules.
