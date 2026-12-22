# The founder's weekly hour

Monday, after the agents have run (the brief lands around 08:30). Everything is in the Drive folder **`Product Exit GTM`**: the master sheet **`Product Exit GTM queue`** and the **`GTM inbox`** subfolder. Agents never edit the master; they leave new files in the inbox for you.

1. **Read the brief (2 minutes).** Open this week's `weekly-brief brief` file in `GTM inbox`. If `failed_runs` names an agent, its work for the week is missing; see that agent's `FAILED` file, or its run on claude.ai/code/routines. Paste the row into the master's `Brief` tab if you want a history.

2. **Paste the week's rows into the master (3 minutes).**
   - `outreach-drafter sellers` → select all rows under the header except `RUN NOTES`, paste at the bottom of `Sellers`. These already include the scout's new leads, with drafts on the A/B ones. If the drafter's file is missing, or its `RUN NOTES` row says `no scout file` while a `seller-scout leads` file with today's date exists, paste the scout's file instead (minus its `RUN NOTES` row); the drafter will draft those rows next week.
   - `outreach-drafter existing` (if there is one) → for each row, find the product in `Sellers` by `domain` and paste `channel` and `draft` into it.
   - `seller-scout changes` (if there is one) → for each row, find the product in `Sellers` and set the status and note it gives (for example `declined`, "sold 2026-12-05").
   - `buyer-scout buyers` → paste at the bottom of `Buyers`.
   Then move those inbox files to the trash to keep the folder tidy. Paste every week: agents look only 14 days back, so rows left unpasted longer than that can come back as new leads.

3. **Approve and send (most of the hour).** Filter `Sellers` and `Buyers` on status `drafted`. For each: edit the draft, send it from your own account through the `contact_route`, set `sent` and fill `sent_on`. Anything you rewrote: paste the draft and what you sent into `Voice` (the drafter copies your style from there). Then send the week's follow-ups from `outreach-drafter follow-ups` and set those rows to `followed_up`. Never more than one follow-up.

4. **If there's time:** the `needs_browser` rows (sources the agents can't read). Open each in a browser, and if it's a real lead, fill the empty columns and set `new` so the drafter picks it up next week.

5. **Merge or close the guide pull request** (every other week), and **record replies and calls** in `reply`, `call_booked` and `listed`. Anyone who asks not to be contacted: add a `Do not contact` row for each of their product domains **and** one for their name or handle (so other products they run are skipped too), and set their row to `do_not_contact`.

At launch, set `site_live` to `yes` and fill `site_url` in `Settings`. Drafts from then on offer the free valuation.
