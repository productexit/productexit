# Monitoring

Error tracking, metrics, alert rules and uptime checks (O-6 in
`launch.md`). The code and rules are in the repository. **No Sentry
project, Prometheus, alert route or uptime monitor has been created**; the steps
below are for whoever operates the deployment.

Everything is off until configured.

## At launch

Launch runs **without Sentry, Prometheus or Plausible** (2026-12-07: cost and
simplicity on the 1 GB droplet). `SENTRY_DSN`, `METRICS_TOKEN`,
`VITE_SENTRY_DSN` and `VITE_PLAUSIBLE_DOMAIN` stay unset. What watches the site
instead:

| What | How | Catches |
|---|---|---|
| Outside uptime checks | A free uptime service, every minute, on the three checks under [Uptime checks](#uptime-checks) | The site or API down, the database unreachable, the certificate expiring |
| DigitalOcean alerts | Monitoring agent on; CPU, memory and disk alert policies ([Host](#host-droplet)) | Memory pressure (time to resize), a filling disk |
| Backup alert | A heartbeat check whose URL is `BACKUP_PING_URL`, pinged by `scripts/backup/cron.sh` after each full nightly backup that succeeded, not after pre-deploy dumps (`runbooks/backup-restore.md`) | Backups that stopped |
| Daily log check | `docker compose logs --since 24h server \| grep '"level":"ERROR"'` on the droplet | Unexpected 500s, failing background loops (auctions, emails, Escrow.com sync), webhook failures |
| Weekly admin check | Admin → Emails (failed rows), the moderation queues, and any deal in `awaiting_funding` or later whose Escrow.com state looks stale | A stuck email outbox, a stalled escrow sync |

What nothing alerts on until Sentry or Prometheus is added: errors (they are
only in the logs, so the daily check matters), a background loop that hangs
without erroring, and browser-side errors (users report them). Add server-side
Sentry first (free tier) once there is real money moving, then Prometheus after
a resize to 2 GB. The sections below describe how, and stay valid.

Without Plausible there are no visitor statistics for the site.

| Setting | Where | Effect when empty |
|---|---|---|
| `SENTRY_DSN` | API | Errors are only logged |
| `SENTRY_ENVIRONMENT`, `SENTRY_RELEASE` | API | Environment is `APP_ENV` |
| `VITE_SENTRY_DSN` | SPA, **at build time** | The SDK is never loaded |
| `VITE_SENTRY_ENVIRONMENT`, `VITE_SENTRY_RELEASE` | SPA, at build time | Environment is the Vite mode |
| `METRICS_TOKEN` | API | `/metrics` answers 404 |

These are environment settings only; the admin portal can't change them. A bad
`SENTRY_DSN` is logged and ignored. In production a `METRICS_TOKEN` that is
short (under 32 characters), a placeholder or equal to another key stops startup.

## Error tracking (Sentry)

1. Create two Sentry projects, one Go and one browser JavaScript.
2. In each project turn on **Prevent Storing of IP Addresses** and keep data
   scrubbing on. Choose the data region (US or EU), sign Sentry's DPA, and set
   retention.
3. Set the DSNs:
   * Droplet (`docs/DEPLOYMENT.md`): `SENTRY_DSN` in `/srv/productexit/.env`,
     then `docker compose up -d`. `VITE_SENTRY_DSN` is a variable on the GitHub
     environment, built into the web image by `.github/workflows/images.yml`
     (which also sets the SPA's Sentry environment and release); build and
     deploy new images after changing it.
   * Cloudflare (parked): see `DEPLOYMENT-cloudflare.md`.
4. Add Sentry alert rules for new issues, and check an event arrives from each.

The CSP allows `*.ingest.sentry.io`, `*.ingest.us.sentry.io` and
`*.ingest.de.sentry.io`. A self-hosted or relayed Sentry needs its host added to
`connect-src` in `clients/web/security-headers.conf` (and
`deploy/cloudflare/src/headers.ts`, which the drift tests keep in step).

**Reported:** panics in request handlers and background work, unexpected 500s,
errors in background loops and fire-and-forget emails; in the browser, unhandled
errors, unhandled rejections and render errors caught by the route boundary (not
refused API requests below 500). The same error is sent at most once a minute
(requests) or every 15 minutes (loops) per API process, and a browser tab sends
at most 20.

**Not sent:** request and response bodies, headers, cookies, query strings, full
paths (route patterns only), users, IP addresses, breadcrumbs, local variables,
source lines and host names. Events are rebuilt from an allowlist, and error
messages are scrubbed of email addresses, tokens, keys, URL credentials, IP
addresses and long quoted text (`server/internal/errtrack`,
`clients/web/src/lib/error-scrub.ts`). Free text can't be scrubbed perfectly: a
person's name inside an error message could get through, so never put user input
into error messages.

Not covered: Caddy, nginx and the droplet itself (use their logs and
DigitalOcean's monitoring), and startup failures that stop the process (they are in the
logs, and the uptime check catches them). Source maps aren't built or uploaded,
so browser stack traces are minified.

## Metrics

`GET /metrics` serves Prometheus text format to a request with
`Authorization: Bearer $METRICS_TOKEN`. Generate it with
`openssl rand -base64 48`. Without the token it answers 401; with none
configured, 404.

| Metric | Labels | Meaning |
|---|---|---|
| `productexit_loop_runs_total` | `loop` | Finished iterations |
| `productexit_loop_errors_total` | `loop` | Errors and panics, including ones the loop carried on from |
| `productexit_loop_last_run_timestamp_seconds` | `loop` | Last finished iteration (0 before the first) |
| `productexit_loop_last_success_timestamp_seconds` | `loop` | Last iteration with no errors |
| `productexit_loop_interval_seconds`, `..._registered_timestamp_seconds` | `loop` | Expected cadence, and when the loop started |
| `productexit_loop_leader` | `loop` | 1 while this instance holds the loop's leader lock and runs it, 0 while it follows |
| `productexit_http_requests_total` | `method`, `route`, `status` | Requests. `route` is the pattern or `unmatched`; webhooks are `/api/v1/webhooks/...` |
| `productexit_http_request_duration_seconds` | `method`, `route` | Latency histogram |
| `productexit_email_outbox_rows` | `status` | `pending` and `failed` rows |
| `productexit_email_outbox_due_rows`, `..._oldest_due_age_seconds` | | Backlog |
| `productexit_email_outbox_up` | | 0 when the outbox query fails |
| `productexit_email_delivery_failures_total` | `outcome` | `retry` or `gave_up` |
| `productexit_escrow_sync_failures_total` | | Failed syncs, webhooks and refreshes, and mismatches |
| `productexit_boost_overspend_total` | | Boosts whose Meta spend passed their media budget by more than 2% (once per boost) |
| `productexit_boost_spend_guard_holds_total` | | Boost launches held by `boost_max_open_budget_cents` |
| `productexit_boost_launch_gave_up_total` | | Boosts the Marketing API launcher stopped retrying (a staff task is open) |

Plus the standard `go_*` and `process_*` metrics. The loops are
`account_deleter`, `analytics_scheduler`, `auction_closer`, `boost_launcher`, `boost_scheduler`, `boost_syncer`, `data_exporter`,
`deal_schedules`, `email_sender`, `escrow_syncer`, `exclusivity_reminders`,
`executed_documents`, `fx_refresher`, `github_syncer`, `newsletter_scheduler`, `offer_expirer`,
`promotion_scheduler`, `proof_of_funds_maintainer`, `rate_limit_janitor`,
`referral_approver`, `revenue_importer`, `review_scheduler`, `social_poster`, `traffic_importer` and
`watch_scheduler`. A new loop needs `metrics.NewLoop` and `loop.Run` (a test
checks `app.go`).

Every instance starts every loop, but only one runs each (`internal/leader`: a
session advisory lock per loop on a dedicated connection, re-checked before every
iteration and retried every 10 s). Followers skip the iteration and record no
run, so the loop alerts aggregate by `(job, loop)` across instances; on one
instance (the droplet) it leads everything. A dropped connection
releases the locks, and another instance takes over within about 10 s and runs
at its next tick.

Counters restart at zero with the process. Each instance reports its own loops
and requests; the outbox gauges are the same on every instance.

### How a scraper reaches it

* **Droplet (compose):** on the 1 GB launch droplet there is **no room for
  Prometheus** (it and Alertmanager need 200–300 MB). Until you resize, rely on
  Sentry (loop errors and panics are reported there), the outside uptime
  checks and DigitalOcean's host alerts. What that misses is a loop that hangs
  without erroring (`BackgroundLoopStalled`), a loop with no leader, and outbox
  backlog alerts: check Admin → Emails for failed rows weekly until then. Once
  the droplet has 2 GB or more: nginx does not proxy `/metrics` (on `:3000` that
  path is just the SPA). Run Prometheus and Alertmanager as containers on the droplet,
  attached to the compose network (`productexit_default`), and scrape
  `server:8080/metrics`. Don't publish the API's port to do it, and don't
  expose Prometheus publicly (bind its UI to `127.0.0.1` and use an SSH tunnel).
  A hosted Prometheus can't reach the API this way; run an agent on the droplet
  that scrapes locally and remote-writes instead. In development use
  `localhost:8080/metrics`.
* **Cloudflare (parked):** there is one container and no private network to it, so the
  Worker exposes `https://<host>/_edge/metrics`, which forwards to the
  container's `/metrics` with `Cache-Control: no-store`. It is reachable from the
  internet and protected only by the token (plus Cloudflare Access, if you add a
  policy with a service token for it). Set `METRICS_TOKEN` with
  `npx wrangler secret put METRICS_TOKEN --env <environment>`. If WAF or bot
  rules challenge the scraper, exempt that path. Worker invocation logs stay off.

Rotate the token by setting a new value (this restarts the API) and updating the
scraper.

## Alerts

1. Run Prometheus (or a hosted service that accepts its rules and can scrape a
   bearer-token target) with `deploy/monitoring/prometheus.example.yml` and
   `alerts.yml`. The rules expect the job name `productexit-api`. Use one
   Prometheus, or an extra label, per environment.
2. Run Alertmanager and route on `severity`: `page` to whoever is on call (phone
   or paging service), `ticket` to a team channel or inbox. For example:

   ```yaml
   route:
     receiver: team
     group_by: [alertname, loop, route]
     repeat_interval: 12h
     routes:
       - matchers: ['severity="page"']
         receiver: oncall
         repeat_interval: 2h
   receivers:
     - name: team      # email_configs or slack_configs
     - name: oncall    # pagerduty_configs, opsgenie_configs, ...
   ```

   Send alerts by a path that doesn't depend on Product Exit's own SMTP account.
3. Fire a test alert and confirm it arrives.

Check rule changes with
`promtool check rules alerts.yml && promtool test rules alerts.test.yml` in
`deploy/monitoring/`. The thresholds are starting points; tune them after launch.

| Alert | First things to check |
|---|---|
| `APIScrapeFailing`, `APIMetricsMissing` | Is the API up? Does the token match? |
| `HighServerErrorRate` | Sentry, API logs, database |
| `WebhookServerErrors` / `WebhookClientErrors` | The signing secret or token in Admin, Integrations; the sender's delivery log, and redeliver |
| `BackgroundLoopStalled` | A hung database or partner call; restart the API |
| `BackgroundLoopNoLeader` | The leader connection failing (API logs: "leader connection failed"), or `DATABASE_URL` going through a transaction pooler |
| `BackgroundLoopFailing`, `BackgroundLoopErrors` | Sentry issues tagged with the `loop` |
| `AuctionCloserErrors` | `close auction` log lines; auctions past `ends_at` |
| `EscrowSyncErrors` | Escrow.com status and credentials; `escrow` log lines; mismatched transactions need a person |
| `EmailOutboxFailedRows` | Admin, Emails: the stored error |
| `BoostOverspend` | Pause the campaign in Ads Manager, check its ad set's lifetime budget; `boost spend is over its media budget` log line names the boost (`docs/runbooks/boosts.md`) |
| `BoostSpendGuardHolding` | `platform_settings.boost_max_open_budget_cents` against the open boosts; the held boost's last error on `/admin/boosts` |
| `BoostLaunchGaveUp` | The boost's `boost_launch_failed` staff task and last error; the Meta connection on Admin, Integrations; then Retry |
| `EmailOutboxStuck`, `EmailDeliveryRetries` | SMTP settings and the provider |
| `EmailOutboxUnreadable` | Database |

An escrow transaction that stays mismatched, or a permanently failing item, keeps
its alert firing until someone fixes it.

## Uptime checks

Use an outside service (so it still works when the host is down), from two or
more regions, every minute, alerting after two or three failures:

| Check | Expect |
|---|---|
| `https://<host>/health/ready` | 200 and `"ready"`. 503 means the API can't reach the database |
| `https://<host>/` | 200 and the body contains `og:title` |
| TLS certificate | More than 14 days left |

Match the body as well as the status. If the API is down, `/` still answers 200
with the plain app shell, which has no `og:title`. nginx routes `/health/ready`
to the API. `GET`
and `HEAD` are both accepted by the API. A Prometheus-only setup can use the
blackbox exporter, but run it somewhere else.

## Host (droplet)

Turn on DigitalOcean's monitoring agent (a checkbox at creation) and add alert
policies for CPU above 80% for 10 minutes, memory above 85%, and **disk above
80%**: Postgres, images and logs share the one disk. Alert when no backup dump
has appeared in 26 hours (`runbooks/backup-restore.md`).

## Logs

API logs are JSON on stdout, kept by Docker's `json-file` rotation (set in
`/etc/docker/daemon.json`, `docs/DEPLOYMENT.md`; about 250 MB per container).
Read them with `docker compose logs`. For longer retention or search, ship them
to a log service; keep the Escrow.com webhook path out of any access log.
