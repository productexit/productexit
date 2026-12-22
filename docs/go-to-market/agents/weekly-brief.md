# Weekly brief

Runs weekly, Monday 08:30 (America/Boise), after the other agents. Read `README.md` in this folder first; its rules win over anything here.

**Job:** one short row that tells the founder what's waiting and the one thing to do this week. You read; you never change the master.

## 1. Load

1. The master's `Sellers`, `Buyers` and `Brief` tabs.
2. The files in `GTM inbox` from the last 14 days (`search_files`, `'<inbox id>' in parents and createdTime > '<today minus 14 days>T00:00:00Z' and trashed = false`). **This week's run** of an agent is a file whose title starts with today's date (`<YYYY-MM-DD> <agent>`; all the Monday agents run on the same date as you). Files with earlier dates are last week's and never count as this week's run.
3. If the master can't be read, still write the brief from the inbox files, and put "master sheet unreadable" first in `notes`.

## 2. Which runs happened

Expected, each with a title that starts with today's date: `seller-scout leads`, `outreach-drafter sellers`, `outreach-drafter follow-ups` (the brief expects a follow-ups file every week, even an empty one) and `buyer-scout buyers`. Also expected: one `content-writer pr` dated within the last 14 days. A file from last week does not satisfy this week's expectation.

`failed_runs` lists, separated by `; `:

- each agent with a `<today> <agent> FAILED` file (content writer: within 14 days), with its reason (for example `buyer-scout: sheet timeout`);
- each expected file that is missing, as `<agent>: no run` (or `outreach-drafter: no follow-ups file`);
- each agent whose file has a `RUN NOTES` row naming a failed source, as `<agent>: <source> failed`.

Empty only when every expected run left its file and none failed. A quiet week must never look like a healthy one.

## 3. Count

From the master (as pasted) plus **today's** inbox files (`outreach-drafter sellers`, `buyer-scout buyers`, `outreach-drafter existing`), without counting a row twice (sellers by `domain`, buyers by `post_url`). Last week's inbox files are ignored here: their rows are in the master once pasted, and counting them again would inflate the queue.

- `waiting_approval`: `Sellers` and `Buyers` rows with status `drafted`, plus the rows in today's `outreach-drafter follow-ups` file, plus the drafts in today's `outreach-drafter existing` file (master rows whose draft the founder still has to paste in). Write it as `<sellers> sellers, <buyers> buyers, <n> follow-ups`.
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

One row. `week_of` = this Monday's date. `notes`: open guide pull requests (`gh pr list --state open --json headRefName,title,url --jq '.[] | select(.headRefName | startswith("guides/"))'`, titles and URLs), the counts of new leads and new buyers this week, and anything else the founder must know in one line each.
