# Deploying to Cloudflare (parked)

> **Not the launch plan.** Since 2026-12-07 Product Exit launches on one
> DigitalOcean droplet: see [`DEPLOYMENT.md`](DEPLOYMENT.md). This guide and
> `deploy/cloudflare/` are kept for later scaling and are not maintained against
> launch. The repo's drift tests still keep the Worker in step with nginx.

Everything is in `deploy/cloudflare/` (Worker and `wrangler.jsonc`),
`server/Dockerfile.cloudflare` and `server/cloudflare/entrypoint.sh`.
Nothing here has been deployed to a real Cloudflare account yet; see
[What is not verified](#what-is-not-verified).

## Design

```
visitor ──TLS──> Worker ──> static assets (the built SPA)
                   │
                   └──> Durable Object "api" ──> one container: Go API
                                                  │                    │
                             Postgres (managed, TLS)          one R2 bucket (S3 API)
                                                     images, data room, exports
```

| Concern | Choice | Why |
|---|---|---|
| Compute | One Cloudflare Container behind one Durable Object, `durable_object` scheduling policy | Runs the existing Go binary. The older `default` policy is deprecated by Cloudflare. The new one is in **public beta**. |
| Always on | A cron trigger every minute starts and health-checks it; a six-hour inactivity timeout | About twenty background loops (auctions, email outbox, escrow sync) must run without visitors. |
| SPA and routing | The Worker plus Workers static assets, in place of nginx | `src/routes.ts` mirrors `clients/web/nginx.conf`, and tests fail if they drift. Cloudflare compresses at the edge. |
| Images, data room and exports | One private R2 bucket through the app's S3 driver | Container disks are wiped on every restart. Keys are `avatars/`, `logos/`, `product-images/`, `og/`, `exports/` and `<product>/<file>`. No mount, so the bucket does not force a single instance. |
| Database | A managed Postgres outside Cloudflare, connected directly | D1 is SQLite. Hyperdrive is a Worker binding with transaction pooling: a container can't use it, and it doesn't support the session advisory lock migrations take. |
| Migrations | `server/cmd/migrate`, run by the deploy script before the new code | A failed migration stops the deploy while the old version keeps serving. The container runs with `RUN_MIGRATIONS=false`. |
| Secrets | Worker secrets, passed to the container when it starts | Never in the repository. |

Cloudflare Tunnel in front of a separate host was the fallback. It wasn't needed:
the app runs unchanged in a container locally, apart from the client-address
setting below. Revisit it if the beta limits or the points under
[Known limits](#known-limits) are not acceptable.

### How a request is handled

* `/api/*`, `/public-api/*`, `/robots.txt`, `/sitemap.xml`, `/sitemaps/*` and
  `/r/{code}` go to the API. Bodies are limited to 52 MiB on `/api/` and 1 MiB elsewhere.
* `/`, `/listings/…`, `/u/…`, `/c/…`, `/legal/…`, `/sold` and `/guides` go to the
  API's SEO renderer, falling back to the plain `index.html` on a 5xx, an
  unreachable API or after 10 seconds.
* The renderer fetches `index.html` from `http://<your host>/index.html`. The
  Worker intercepts that inside Cloudflare and answers from its own assets.
* Everything else is a static file or the SPA. Security headers come from the
  Worker (`src/headers.ts`, checked against `security-headers.conf`).
* `/_edge/ready` and `/health/ready` report whether the API can reach its database.
* `/_edge/metrics` forwards to the API's `/metrics`, which needs `METRICS_TOKEN`
  (`MONITORING.md`).

### One instance, and what that means

The Worker starts one container: one Durable Object owns the name, and every
request goes there. Object storage does not require that. Images, the data
room and exports share one bucket through the S3 API, so another API process
can use the same objects. This deployment still runs a single container.

* A deploy that changes the server image or any setting replaces the container:
  `SIGTERM`, drain, start. Expect **some seconds of 502/503 on the API**
  (public pages fall back to the plain shell).
* A deploy that leaves the image digest unchanged (a web-only deploy from a
  machine with a warm Docker cache) doesn't restart it; a fresh CI runner
  rebuilds the image, so expect a restart there. Without one, the API keeps the
  old `index.html` for up to a minute, and public pages loaded in that minute can
  point at build files that are gone.
* Cloudflare restarts hosts now and then and promises no minimum run time. The
  next request or the next cron tick (within a minute) starts a new container.
  The background loops are idempotent and resume.
* No high availability and no horizontal scaling. Raise `INSTANCE_TYPE` to scale up.

### Uploads and durability

The container sets `STORAGE_DRIVER=s3`. Avatars, logos, gallery images, Open
Graph cards, data-room files and account exports are objects in `S3_BUCKET`.
The container disk holds none of them, and nothing is mounted.

A value saved in **Admin → Integrations → file storage** overrides those
settings for every one of those objects. Leave the fields empty unless you
mean to point the deployment at a different bucket. Switching drivers or
buckets does not copy objects. To move them yourself:

* New local files are `AVATAR_DIR/avatars/`, `logos/`, `product-images/` and
  `og/`, plus the sibling `dataroom/` directory (its relative paths are already
  the object keys, including `exports/`).
* Files from before prefixes sit directly in `AVATAR_DIR`: `<user id>.<ext>`
  goes under `avatars/`, `logo-<product id>.<ext>` under `logos/`, and
  `img-<image id>.<ext>` under `product-images/`.
* Open Graph cards are rebuilt on demand. Old `og/<id>-<hash>.png` files can
  be left behind.

### Client addresses (rate limits)

The API container's peer address isn't documented, so `TRUSTED_PROXIES` can't be
set to a range. Instead the Worker drops whatever the visitor sent, copies
Cloudflare's `CF-Connecting-IP` into `X-Proxy-Client-Ip`, and the Durable Object
adds `X-Proxy-Secret`, a random value it generates and stores itself. The API
believes the address only with that secret (`PROXY_SHARED_SECRET`); otherwise
every request counts against one address, which is strict but not spoofable.
There is no secret for you to create, and `TRUSTED_PROXIES` stays unset.

Keep Cloudflare's **Remove visitor IP headers** transform off.

## First-time setup

Do all of this for **staging first**, then again for production. The two share
nothing: Worker, container, buckets, database, keys, secrets and hostname.

### 1. Accounts and tools

* A Cloudflare account on the **Workers Paid** plan (Containers require it), with
  your domain as an active zone. R2 enabled.
* Locally: Docker (running), Go (version in `server/go.mod`), Node 22.12 or later,
  `shellcheck` for `make cf-check`.
* `cd deploy/cloudflare && npm ci && npx wrangler login`

### 2. Zone settings (dashboard)

* SSL/TLS: minimum version TLS 1.2; **Always Use HTTPS** on.
* Turn **off** features that rewrite pages or inject scripts, which break the CSP:
  Rocket Loader, Email Address Obfuscation, automatic Web Analytics.
* Do not challenge machines: Bot Fight Mode, "Under Attack" mode and managed
  challenges block webhooks and the partner API. If you use WAF rules, skip
  `/api/v1/webhooks/*`, `/public-api/*` and `/api/v1/email/unsubscribe`.
* Keep Logpush and any log export away from request paths, or redact
  `/api/v1/webhooks/escrowcom/<token>`.

### 3. R2

```bash
cd deploy/cloudflare
for env in staging production; do
  npx wrangler r2 bucket create productexit-$env-dataroom
done
```

Keep each bucket private (no public access, no custom domain). Pass `--location`
to put it near the database. In the dashboard create an **R2 API token** with
*Object Read & Write*, limited to that bucket, per environment (two in all).
Note the access key ID and secret. Images, the data room and exports share it.

### 4. Database

Create one Postgres 16 or later per environment (separate instances, or at least
separate databases and roles). Requirements:

* A **direct or session-mode** connection. Not a transaction pooler: for example
  PlanetScale Postgres port 5432 (not 6432), or Neon's host without `-pooler`.
  Migrations and the background-loop leader locks (`internal/leader`, on one
  dedicated connection) are session advisory locks.
* TLS. Use `sslmode=verify-full&sslrootcert=system`. For a provider with its own
  CA, keep `sslmode=verify-full`, leave out `sslrootcert`, and set the PEM as the
  `DATABASE_CA_PEM` secret (and `PGSSLROOTCERT=<file>` for the migrate step).
* The `pgcrypto` and `citext` extensions allowed.
* **Point-in-time recovery on** (O-5), and no scale-to-zero in production: the
  background loops query all the time.
* Reachable from the public internet. Containers have no fixed outbound address,
  so IP allowlists don't work.
* A region close to `DO_LOCATION_HINT`. Each request makes several queries.

PlanetScale can be created and billed from the Cloudflare dashboard; any provider
that meets the list works.

The API's URL should set the pool size, for example
`postgres://app:…@host:5432/productexit?sslmode=verify-full&sslrootcert=system&pool_max_conns=20`.
Don't use the password `productexit`; startup refuses it.

### 5. Configure `wrangler.jsonc`

For each environment replace `staging.example.com` / `www.example.com` (in both
`routes` and `PUBLIC_WEB_ORIGIN`) and `<ACCOUNT_ID>`, and set `DO_LOCATION_HINT`
(`wnam`, `enam`, `weur`, `eeur`, `apac`, …). The hint is honoured when the object
is first created. `custom_domain: true` creates the DNS record and certificate;
the hostname must not already have a record. Redirect the apex to `www` with a
Redirect Rule.

```bash
node scripts/check-config.mjs staging
```

### 6. Secrets

Write a file **outside the repository**, one per environment, dotenv format:

```bash
DATABASE_URL='postgres://…'
JWT_SECRET='…'                      # openssl rand -base64 48
SETTINGS_ENCRYPTION_KEY='…'         # openssl rand -base64 48 (a different value)
S3_ACCESS_KEY_ID='…'                # the R2 token for images, the data room and exports
S3_SECRET_ACCESS_KEY='…'
SMTP_HOST='…'
SMTP_PORT='587'
SMTP_USERNAME='…'
SMTP_PASSWORD='…'
EMAIL_FROM='Product Exit <no-reply@your-domain>'
```

The first five are required; a deploy fails without them. Single-quote values
(`$` is otherwise expanded). Store the two keys in a password manager: losing
`SETTINGS_ENCRYPTION_KEY` loses saved credentials, connector keys and two-factor
secrets. Any name in `src/env.ts` can be added; integration credentials may
instead be entered in Admin → Integrations.

Staging uses **sandbox or test** credentials only. `wrangler.jsonc` points its
Escrow.com base at the sandbox. Use an SMTP sandbox so it can't email real people.

### 7. First deploy

```bash
export MIGRATE_DATABASE_URL='postgres://…?sslmode=verify-full&sslrootcert=system'
SECRETS_FILE=/path/to/staging.secrets deploy/cloudflare/scripts/deploy.sh staging
```

Then delete the secrets file. The first deploy can take several minutes while the
image is provisioned, so the smoke test may need re-running:
`deploy/cloudflare/scripts/smoke.sh staging`.

Production also needs `CONFIRM_PRODUCTION=yes` and, for analytics,
`VITE_PLAUSIBLE_DOMAIN`.

### 8. First admin

1. With SMTP configured, sign up on the site with your own address and click the
   confirmation link.
2. `npx wrangler secret put BOOTSTRAP_ADMIN_EMAIL --env <environment>`. Changing a
   secret restarts the container, and the account is promoted at startup.
3. Sign in, turn on two-factor (admin routes require it).

To restart the container at any other time, put a new value in the
`RESTART_TOKEN` secret.

### 9. Partner callbacks

| Service | URL on `https://<host>` |
|---|---|
| Stripe webhook | `/api/v1/webhooks/stripe` |
| Stripe Connect webhook / redirect | `/api/v1/webhooks/stripe/connect` / `/api/v1/oauth/stripe/callback` |
| Escrow.com webhook | `/api/v1/webhooks/escrowcom/<ESCROW_WEBHOOK_TOKEN>` (`ESCROW_WEBHOOK_TOKEN_PREVIOUS` is also accepted while rotating; see `docs/runbooks/webhook-secret-rotation.md`) |
| Checkr webhook | `/api/v1/webhooks/checkr` |
| GitHub App callback / webhook | `/github/callback` / `/api/v1/webhooks/github` |

Event lists are in the launch configuration checklist in `launch.md`.

### 10. Deploying from GitHub (optional)

`.github/workflows/deploy-cloudflare.yml` runs only when started by hand. Create
GitHub environments `staging` and `production` (add required reviewers to
production), each with secrets `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`
and `MIGRATE_DATABASE_URL`, and the variable `VITE_PLAUSIBLE_DOMAIN`. The token
needs to edit Workers scripts, routes, containers and R2 on this account and
zone; start from the "Edit Cloudflare Workers" template and add what the first
run reports as missing. Application secrets stay in Cloudflare, not GitHub.

### Keeping staging private (optional)

Staging answers with `X-Robots-Tag: noindex`. To require sign-in, put Cloudflare
Access on its hostname, with bypass policies for the webhook and callback paths
above, and set `CF_ACCESS_CLIENT_ID` / `CF_ACCESS_CLIENT_SECRET` (a service
token) for the smoke test.

## Everyday deploys

```bash
MIGRATE_DATABASE_URL=… make deploy-staging
MIGRATE_DATABASE_URL=… CONFIRM_PRODUCTION=yes make deploy-production
```

The script checks the config, tests the Worker, builds the SPA, dry-runs the
build, migrates, deploys and smoke-tests. Never run two deploys of one
environment at once. Deploy the same commit to staging first.

**Migrations must work with the previous release**, which keeps running until the
new container is up, and which you may roll back to. Add first, remove in a later
release.

Plain `npx wrangler deploy` skips the migration and the checks. Always pass
`--env`: without it you would create a stray `productexit-local` Worker.

## Rollback

1. Most reliable: check out the last good commit and run the deploy script again.
   The migrate step ignores applied migrations it doesn't know about.
2. Faster: `npx wrangler deployments list --env production`, then
   `npx wrangler rollback <version-id> --env production`. This restores the
   Worker, its static files, its image reference and its settings; the Durable
   Object then replaces the container. It fails if that image was deleted
   (`wrangler containers images delete`) or across a Durable Object class change.
   **Rehearse it in staging**: rollback with this beta policy is untested.
3. The database is **never** rolled back by either. For bad data, restore with
   point-in-time recovery into a new database, then
   `npx wrangler secret put DATABASE_URL --env production`. Files in R2 are not
   rewound with it.

## Operating it

* Health: monitor `https://<host>/health/ready` and `/`. Error tracking, metrics
  and alerts are described in `MONITORING.md`.
* Logs: the dashboard (Workers → the Worker → Observability, and Containers).
  API logs are JSON. Retention is seven days and logs are billed. Worker
  invocation logs are **off** because they record URLs, including the Escrow.com
  token; don't turn them on, and don't use `wrangler tail` on a shared screen.
* Instances: `npx wrangler containers list`, then `containers instances <id>`.
* Secrets: `npx wrangler secret put NAME --env …` takes effect at once and
  restarts the API. Rotating `JWT_SECRET` breaks unsubscribe and share links;
  changing `SETTINGS_ENCRYPTION_KEY` orphans saved credentials.
* Cost, roughly: an always-on `standard-1` container is billed for 4 GiB of
  memory and 8 GB of disk all month (about USD 25 to 30 per environment at the
  published rates, plus active CPU), on top of the plan, the database, R2 and
  logs. `basic` is cheaper; try it in staging and watch memory (password hashing
  and PDF watermarking).

## Running it locally

```bash
cd deploy/cloudflare
npm ci
cp .dev.vars.example .dev.vars     # point it at a throwaway Postgres and S3 service
(cd ../../clients/web && npm run build)
(cd ../../server && DATABASE_URL=… go run ./cmd/migrate)
npx wrangler dev --test-scheduled
curl 'http://localhost:8787/__scheduled?cron=*+*+*+*+*'   # start the container
./scripts/smoke.sh http://localhost:8787                  # HSTS and friends included
```

The API container reaches Postgres and the S3 endpoint over the Docker network,
so `.dev.vars` must not use `127.0.0.1` for either. Local `wrangler dev` prints
request URLs.

## Verifying client IPs in staging

Per-IP rate limits, login lockout and signup audit rows all depend on the API
seeing the real client address. This has not been run against a real proxy yet.
To check it:

1. Confirm staging has `PROXY_SHARED_SECRET` set (Worker and API container) or
   `TRUSTED_PROXIES` set to the proxy addresses, and `APP_ENV=production`.
2. From a machine whose public address you know, send a signup (or a failed
   login) through the staging domain with a forged header, for example:
   `curl -i -X POST https://<staging>/api/v1/auth/login -H 'Content-Type: application/json' -H 'X-Forwarded-For: 6.6.6.6' -H 'X-Proxy-Client-Ip: 6.6.6.6' -d '{"email":"nobody@example.invalid","password":"x"}'`
3. Read the newest `audit_log` row (`login_failed`) or, for a signup,
   `legal_acceptances.ip`. The recorded address must be your real one, not
   `6.6.6.6` and not a proxy or container address.
4. Repeat step 2 more than the `login_ip` limit; the response should become
   `429 RATE_LIMITED` for your address only, and a second machine must not be
   limited.
5. If the row shows a proxy address, `TRUSTED_PROXIES` or the shared secret is
   wrong; if it shows `6.6.6.6`, stop and treat it as a bug.

## Known limits

* The `durable_object` container policy is a public beta.
* One container, brief API downtime on server deploys, no failover. The bucket
  itself can be shared by more than one API process.
* The container and its Durable Object may run away from each other and from the
  database; `DO_LOCATION_HINT` is a hint, and there is no region pin (only a
  jurisdiction on the Durable Object).
* No fixed outbound IP, in case a partner wants an allowlist (ask Escrow.com).
* All requests pass through one Durable Object, which has a throughput ceiling.
  Fine at launch volume.

## What is not verified

Checked locally: unit tests, `wrangler deploy --dry-run`, and `wrangler dev` with
the real container, a TLS Postgres and a local S3 emulator. Not checked, because
it needs a Cloudflare account. Confirm each in staging:

* [ ] The first deploy, custom domain, certificate and cron trigger.
* [ ] R2: upload, replace and delete an avatar, a logo and a gallery image;
      load a social preview image; restart the container and load them all again.
* [ ] Data-room upload and download, and an account export.
* [ ] SMTP leaves the container on port 587 or 465 (send a password reset).
* [ ] The database is reachable with `verify-full`.
* [ ] Rate limits see real addresses: `legal_acceptances.ip` for a test signup is
      yours, including when the request carries a forged `X-Forwarded-For`.
* [ ] A deploy and a changed secret each replace the running container.
* [ ] The container stays up overnight with no visitors, and returns after
      `wrangler containers` shows it stopped.
* [ ] The Escrow.com token appears in no Cloudflare log or analytics view.
* [ ] `npm run test:e2e` (CSP) with `E2E_BASE_URL` set to staging.
* [ ] Rollback.

## Still to do before launch

Backups and a restore drill (O-5). R2 has **no object versioning**: copy the
bucket on a schedule to a second bucket or provider, and restore it together
with the database. Creating the Sentry projects, Prometheus, alert routes and
uptime checks in `MONITORING.md` (O-6). Production partner accounts
(O-8). Counsel and the rest of `launch.md`.
