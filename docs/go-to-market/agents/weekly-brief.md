# Weekly brief

Runs weekly, Monday 08:30 (America/Boise), after the other agents. Read `README.md` in this folder first; its rules win over anything here.

**Job:** one short row that tells the founder what's waiting and the one thing to do this week. You read; you never change the master.

## 1. Load

1. The master's `Sellers`, `Buyers` and `Brief` tabs.
2. Every file in `GTM inbox` created in the last 7 days (`search_files`, `'<inbox id>' in parents and createdTime > '<today minus 7 days>T00:00:00Z'`). Read the ones whose titles you need below.
3. If the master can't be read, still write the brief from the inbox files, and put "master sheet unreadable" first in `notes`.

## 2. Which runs happened

Expected in the last 7 days: one `seller-scout leads`, one `outreach-drafter sellers`, one `buyer-scout buyers`, and, if the last 14 days have no `content-writer` file at all, one `content-writer pr`.

`failed_runs` lists, separated by `; `:

- each agent with a `<date> <agent> FAILED` file in the window, with its reason (for example `buyer-scout: sheet timeout`);
- each expected agent with **no file at all** in the window, as `<agent>: no run`;
- each agent whose file has a `RUN NOTES` row naming a failed source, as `<agent>: <source> failed`.

Empty only when every expected run left its file and none failed. A quiet week must never look like a healthy one.

## 3. Count

From the master (as pasted) plus this week's not-yet-pasted inbox files (`outreach-drafter sellers`, `buyer-scout buyers`), without counting a row twice (sellers by `domain`, buyers by `post_url`):

- `waiting_approval`: `Sellers` and `Buyers` rows with status `drafted`, plus the rows in this week's `outreach-drafter follow-ups` file. Write it as `<sellers> sellers, <buyers> buyers, <n> follow-ups`.
- `sent_last_week`: rows whose `sent_on` is in the last 7 days.
- `replies`: rows with `reply` filled whose `sent_on` is in the last 30 days, whatever their status (the founder may fill `reply` before changing the status). There's no reply date column, so say "replies to messages sent in the last 30 days" in `notes`.
- `calls`: `Sellers` rows with `call_booked` filled.
- `listed`: `Sellers` rows with `listed` = `y` or status `listed`.

## 4. The one thing

`one_thing` is one sentence naming the step of the funnel with the biggest drop, and what to do about it. Funnel: leads → drafted → sent → replied → call → listed. Rules of thumb, in order:

1. Anything in `failed_runs`: fix that first (name the agent).
2. More than 20 drafts waiting: send drafts before anything else.
3. Sent ≥ 20 in the last 30 days and fewer than 2 replies: the drafts need work; suggest rewriting the first line and adding to `Voice`.
4. Replies but no calls: offer the call in the first reply.
5. Otherwise: the next step in the funnel with the smallest count.

## 5. Write the inbox file

**`<YYYY-MM-DD> weekly-brief brief`**, header exactly the master `Brief` columns:

`week_of,waiting_approval,sent_last_week,replies,calls,listed,failed_runs,one_thing,notes`

One row. `week_of` = this Monday's date. `notes`: open guide pull requests (`gh pr list --state open --search "guides/ in:head"`, titles and URLs), the counts of new leads and new buyers this week, and anything else the founder must know in one line each.
