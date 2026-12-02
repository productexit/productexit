# Seller scout

Runs weekly, Monday 05:00 (America/Boise). Read `README.md` in this folder first; its rules win over anything here.

**Job:** find about **50 new seller leads**, tier each one, and record why they might sell and how to reach the founder through their own product. You research; you don't draft or contact anyone.

## 1. Load what's already known

1. Read the master sheet's `Sellers` and `Do not contact` tabs (`Do not contact` holds domains, product names and people's names or handles), and every inbox file from the last 14 days whose title contains `seller-scout leads` or `outreach-drafter sellers`.
2. Build the set of known keys: every `domain` (normalised, see `README.md`) and, for rows without one, every `url`. Also note every `source` URL already recorded.
3. If the master can't be read, stop and write the `FAILED` file. Never add rows you couldn't de-duplicate.

## 2. Re-check open marketplace leads

For each master `Sellers` row with status `new` whose `source` is a marketplace listing (trustmrr.com, microns.io, flippa.com, acquire.com, sideprojectors.com): open the listing.

- Sold, withdrawn, "under offer" or gone (404, or redirected to a search page): add a row to this run's **changes** list: `domain`, `url`, `status` = `declined`, `notes` = `sold/withdrawn <YYYY-MM-DD>: <what the page showed>`.
- Unreachable (timeout, 5xx): leave it; note it in the run's `notes` row.

## 3. Find new leads

Work the sources in `docs/go-to-market/sellers.md` §5 in this order, until you have **~50 new rows** in total. At most **20 rows per source** per run.

1. **First run only** (the master `Sellers` tab is empty and there are no earlier `seller-scout` inbox files): start with the tier A and B leads in `sellers.md` §3 (§3.1 to §3.6, about 33). For each, open the listing, re-check it's still live (§2 above), find the product's own site, and fill the row.
2. **§5.1 revenue directories:** TrustMRR's directory, Open Startups pages, Baremetrics Open Startups, Scrappy Startups, SaaSBoard. Filter: $1k–$15k MRR; flat or falling for 6+ months; or the founder has visibly moved to something new.
   - TrustMRR: the list is `https://trustmrr.com/startups/page/<N>` (the `?page=` parameter is ignored and returns page 1). List cards show only name, MRR and "Revenue (30d)": open each startup page for the website, category, founded date and data status. Pick up where the last run stopped: the highest page number in earlier `RUN NOTES` rows, plus one.
   - TrustMRR shows no trend over time. Usable signals there: "Stripe API key expired" with data last updated more than 30 days ago (the founder stopped maintaining the listing); 30-day revenue well below MRR; age 3+ years at a flat price point; a "for sale" badge. With none of these, write `signal` = `in revenue range; no sale signal shown` rather than inventing one.
   - Skip agencies, consultancies and services (the site sells hours, quotes or projects, not software): they aren't software products.
3. **§5.2 app stores and plugins:** Chrome Web Store, WordPress.org, Shopify App Store, Atlassian Marketplace, Figma community, Zapier/Make, Product Hunt 2022–2024 launches. Use the filters in §5.2 (users, paid tier, stale for 12+ months, Manifest V2).
4. **§5.3 public founder signals:** X, Hacker News, and publicly readable forums, searching the phrases in §5.3. Posts from the last 60 days only. Indie Hackers and Reddit: `needs_browser` (README rule 7).
5. **§5.4 earlier marketplace listings:** withdrawn or expired listings without a sale. Contact route must be the founder's own product, never the marketplace.

For every candidate:

- Normalise `domain`. If the domain, the URL, the `source` URL or the product name is already known (step 1), or any of them or the founder's name or handle you saw is in `Do not contact`, skip it. A product hosted on a shared domain (`*.vercel.app`, `*.netlify.app`, `*.github.io`, `*.carrd.co` and the like) keeps its full host as `domain`. A marketplace listing and the product's own site are one product: once you find the product's site, use its domain as the key.
- **Anonymous listings** (the marketplace hides the product's name or site, as on most Microns and Flippa listings and TrustMRR's "Anonymous startup" cards): don't guess the product. Add the row with `domain` empty, `url` = the listing URL, status `needs_browser` and the note `anonymous listing: product not identifiable`. Never draft for it.
- When you find a product's own site, also check whether its name or description matches a known row that was keyed only on a listing URL (an earlier anonymous or domain-less row). If it does, it's the same product: skip it and say so in `RUN NOTES`.
- Find the product's own site and the founder's own public contact route on it (contact page, support form, the founder profile linked from the site). Write **where**, not an address.
- Tier per `sellers.md` §2. A product with $1k–$15k MRR that is under 12 months old is tier `B` (good revenue, too young to trust as core profile). Age is the founded date the source shows; if none, the earliest date you can find on the site. `C` and `X` → status `parked`.
- The product's own site doesn't load (404, DNS failure): skip the lead and count it in `RUN NOTES`; don't route contact through the directory. A lead you can't verify because the source blocks you → `needs_browser`. Otherwise `new`.
- `signal` is one concrete line ("MRR flat at ~$2k since March 2026; founder now posts about a new app"), never a guess dressed as fact.

## 4. Write the inbox files

**`<YYYY-MM-DD> seller-scout leads`**, header exactly the master `Sellers` columns:

`product,url,domain,source,tier,revenue_shown,seen_on,signal,contact_route,channel,draft,followup_draft,status,sent_on,followup_due,reply,call_booked,listed,notes,added_by,added_on`

Leave `channel`, `draft`, `followup_draft`, `sent_on`, `followup_due`, `reply`, `call_booked`, `listed` empty. `added_by` = `seller-scout`, `added_on` = today. Last row: `product` = `RUN NOTES`, everything else empty except `notes`, which lists sources that failed or were skipped and how many rows each source gave. (The drafter and the founder skip the `RUN NOTES` row.)

**`<YYYY-MM-DD> seller-scout changes`**, only when step 2 found something, header `domain,url,status,notes`.

Before creating the leads file, check:

- every row has `source`, `tier`, `signal`, `contact_route` (except `needs_browser` rows, which may lack `contact_route`) and `seen_on`;
- no `contact_route` contains `@` or a link to trustmrr.com, microns.io, flippa.com, acquire.com or sideprojectors.com messaging;
- no two rows share a `domain`, and none matches a known key.

Fix any row that fails, or drop it.
