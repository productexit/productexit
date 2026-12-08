# Deploying to a DigitalOcean droplet

Launch runs on **one small DigitalOcean droplet** (1 GB RAM, 1 vCPU, about
USD 6/month) with Docker Compose: images built by GitHub Actions
(`.github/workflows/images.yml`) and pulled from GitHub's container registry,
Caddy on the host for TLS, Postgres in a container on the droplet, and uploads
in a DigitalOcean Spaces bucket. Scale later (see [Growing past one droplet](#growing-past-one-droplet)).
The older Cloudflare plan is parked in
[`DEPLOYMENT-cloudflare.md`](DEPLOYMENT-cloudflare.md).

Nothing here has been run on a real droplet yet; see
[What is not verified](#what-is-not-verified).

## Design

```
visitor ──TLS :443──> Caddy (host) ──> 127.0.0.1:3000 web (nginx: SPA, security headers)
                                                    │
                                                    └──> server:8080 Go API ──> postgres (container, volume pgdata)
                                                                  │
                                                                  └──> Spaces bucket (S3 API): images, OG cache,
                                                                       data room, exports
```

| Concern | Choice | Why |
|---|---|---|
| Compute | One droplet, Ubuntu 24.04 LTS, **Basic 1 GB / 1 vCPU / 25 GB** (about USD 6/month), with 2 GB of swap. **Production only, no staging** for now: before launch the production droplet is the test environment, then it is reset ([Before launch](#before-launch-test-then-reset)). | Running needs roughly 450–550 MB at rest (OS and Docker ~200, Postgres ~100–150, API ~60–100, nginx and Caddy ~40); a login adds ~64 MB while the password is hashed, and PDF stamping more. Swap absorbs the spikes. All background loops run in the one API process. Resize to 2 GB (USD 12) from the control panel if the memory alert fires: a reboot, no rebuild. |
| Images | Built in GitHub Actions, pushed to `ghcr.io`, pulled by the droplet (`docker-compose.droplet.yml`) | Installing npm packages and the Vite and Go builds need well over 1 GB. The web image has each environment's `VITE_*` values built in, so images are tagged `<environment>-<sha7>`. |
| TLS | Caddy on the host, automatic Let's Encrypt | One small config file, renews itself. |
| Database | `postgres:16-alpine` from `docker-compose.yml`, volume `pgdata` | The cheapest single-box setup. A direct connection, so loop leadership's session advisory locks work (O-7). No point-in-time recovery: the backups below are the recovery plan. |
| Uploads | One private Spaces bucket through the app's S3 driver (`STORAGE_DRIVER=s3`) | Files survive losing the droplet, and a second droplet can share them later. The API serves every file; the bucket is never public. |
| Migrations | At API startup (`RUN_MIGRATIONS=true`, the compose default) | One instance, so nothing races. A failed migration keeps the API down: take a dump before every deploy. |
| Secrets | `/srv/productexit/.env`, mode 600, plus Admin → Integrations (encrypted in the database) | Never in the repository. |

The prod overlay publishes the web container on **127.0.0.1:3000** and Postgres
on **127.0.0.1:5432** only (for the backup script). Docker's published ports
bypass `ufw`, so use a DigitalOcean **Cloud Firewall**, which sits outside the
droplet.

### Client addresses (rate limits)

Caddy replaces any `X-Forwarded-For` a client sends with the real address (it
trusts no upstream proxies by default). nginx in the web container appends
Caddy's address, which is the Docker bridge gateway, and the API reads the
header from the right, skipping trusted proxies. So `TRUSTED_PROXIES` must cover
the Docker networks: `172.16.0.0/12` (Docker's default pool; DigitalOcean's VPC
uses `10.x`). Check it before launch (O-3, [below](#verifying-client-ips)).

**Do not put Cloudflare's proxy (orange cloud) in front.** Caddy would then see
Cloudflare's addresses as the clients. If the domain's DNS is on Cloudflare,
keep the records "DNS only". Turnstile still works: it is a separate Cloudflare
service.

## First-time setup

### 1. Droplet and network

1. Create the droplet (Ubuntu 24.04, region near your users and partners), with
   an SSH key, monitoring on, and **Backups on** (daily if you can afford it).
   Droplet backups are crash-consistent disk images: a convenience, not the
   database backup.
2. Assign a **Reserved IP** so the address survives rebuilding the droplet.
3. Cloud Firewall: inbound TCP 22 (from your own addresses if you can), 80 and
   443; everything else closed. Outbound open.
4. DNS: `A` (and `AAAA` if you enable IPv6) for `<domain>` and `www.<domain>` to
   the reserved IP.
5. On the droplet: a non-root sudo user, SSH password login off, unattended
   security upgrades on (`sudo dpkg-reconfigure unattended-upgrades`).
6. **2 GB of swap** (required on 1 GB):

   ```bash
   sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile
   sudo mkswap /swapfile && sudo swapon /swapfile
   echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
   echo 'vm.swappiness=10' | sudo tee /etc/sysctl.d/99-swap.conf && sudo sysctl --system
   ```

### 2. Software

```bash
# Docker Engine and the compose plugin (2.24.4 or later: the overlay uses !override)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# Caddy (https://caddyserver.com/docs/install#debian-ubuntu-raspbian), then
# the backup tools (Ubuntu 24.04 has no awscli package; use the snap):
sudo apt install -y postgresql-client-16 git
sudo snap install aws-cli --classic
```

Rotate container logs, or they fill the disk. `/etc/docker/daemon.json`:

```json
{ "log-driver": "json-file", "log-opts": { "max-size": "50m", "max-file": "5" } }
```

then `sudo systemctl restart docker`.

### 3. Spaces

Create two Spaces buckets in a region near the droplet:

* `<name>-uploads`: private. A Spaces access key **limited to this bucket**
  (read/write) for the API.
* `<name>-backups`: private, ideally in a **different region**, with its own key
  that the API never sees. Add a lifecycle rule to expire old dumps (see
  [Backups](#backups)).

No CORS rules are needed: browsers never talk to the bucket.

### 4. Registry, code and `.env`

The repository and its images are private, so the droplet needs two read-only
credentials:

* **Code:** a read-only **deploy key** (Repository → Settings → Deploy keys) for
  the droplet's SSH key. The droplet needs the repo only for the compose files
  and `scripts/`; it never builds.
* **Images:** a classic personal access token with only `read:packages` (GHCR
  doesn't take fine-grained tokens for `docker login`). Better from a bot
  account that can only read the packages.

```bash
sudo mkdir -p /srv/productexit && sudo chown $USER /srv/productexit
git clone git@github.com:productexit/productexit.git /srv/productexit && cd /srv/productexit
echo '<token>' | docker login ghcr.io -u <github user> --password-stdin
sudo cp ~/.docker/config.json /root/.docker/config.json 2>/dev/null || true   # only if you run compose as root
touch .env && chmod 600 .env
```

In GitHub, create the environment `production` (no variables needed: launch
runs without Sentry and Plausible). Then run **Actions → Build images** on
`main`; its summary gives the `IMAGE_TAG` and the commit to check out.

`.env` (beside `docker-compose.yml`). Keep comments on their own lines:
Compose reads `KEY=   # comment` as the value `# comment`, so a blank key
with a trailing comment is not blank. `COMPOSE_FILE` makes plain
`docker compose` use the prod and droplet overlays, so every command below is
short:

```bash
COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml:docker-compose.droplet.yml
# production-<sha7>, from the Build images summary
IMAGE_TAG=

# Core (startup refuses weak or shipped values in production)
# openssl rand -hex 32  (applied only when pgdata is first created)
POSTGRES_PASSWORD=
# openssl rand -base64 48
JWT_SECRET=
# openssl rand -base64 48, different from JWT_SECRET
SETTINGS_ENCRYPTION_KEY=
PUBLIC_WEB_ORIGIN=https://<domain>
TRUSTED_PROXIES=172.16.0.0/12

# Uploads
STORAGE_DRIVER=s3
S3_ENDPOINT=https://<region>.digitaloceanspaces.com
# Spaces accepts this for request signing
S3_REGION=us-east-1
S3_BUCKET=<name>-uploads
S3_ACCESS_KEY_ID=
S3_SECRET_ACCESS_KEY=

# Email: needed before the first admin signs up
SMTP_HOST=smtp.resend.com
# see the note below
SMTP_PORT=2587
SMTP_USERNAME=resend
SMTP_PASSWORD=
# quoted: scripts/backup/cron.sh loads .env with bash
EMAIL_FROM="Product Exit <hello@<domain>>"
# set after you have signed up and confirmed (step 6)
BOOTSTRAP_ADMIN_EMAIL=

# Bot checks: production answers 503 on signup and login without them
TURNSTILE_SITE_KEY=
TURNSTILE_SECRET_KEY=
```

**No Sentry, Plausible or metrics at launch.** `SENTRY_DSN`, `METRICS_TOKEN`
and the web image's `VITE_SENTRY_DSN` and `VITE_PLAUSIBLE_DOMAIN` are left
unset, which turns each off. `MONITORING.md` ("At launch") lists what watches
the site instead. To turn one on later: `SENTRY_DSN` and `METRICS_TOKEN` go in
`.env`; the two `VITE_*` values are variables on the GitHub environment, built
into the web image, so set them there and run Build images again.

`DATABASE_URL` is left unset: the overlay builds it from `POSTGRES_PASSWORD`
and points it at the `postgres` container. Never set `SEED_DEMO_DATA` or
`SKIP_EMAIL_VERIFICATION`. Stripe, Escrow.com, Checkr, GitHub and the other
partner credentials are best entered in Admin → Integrations after the first
admin exists (a stored value wins over the environment).

**SMTP ports.** DigitalOcean blocks outbound SMTP on ports 25, 465 and 587 for
many accounts. Resend also listens on **2587** (STARTTLS), which the mailer
handles. Don't use 2465: the mailer uses implicit TLS only on port 465. If
DigitalOcean has unblocked SMTP for your account, 587 works too.

### 5. Caddy

`/etc/caddy/Caddyfile`:

```
<domain> {
	reverse_proxy 127.0.0.1:3000
}

www.<domain> {
	redir https://<domain>{uri} permanent
}
```

`sudo systemctl reload caddy`. Leave Caddy's access log off (the default): the
Escrow.com webhook URL carries its token in the path, and nginx already skips
logging that location. nginx sends HSTS and the other security headers.

### 6. First start and first admin

```bash
cd /srv/productexit
docker compose pull && docker compose up -d
docker compose logs -f server     # migrations, then "listening"
curl -fsS https://<domain>/health/ready
```

A configuration problem stops the API and lists every issue in the log.

1. Sign up on the site with your own address and click the confirmation link.
2. Put that address in `BOOTSTRAP_ADMIN_EMAIL` in `.env`, then
   `docker compose up -d server` (the account is promoted at startup).
3. Sign in and turn on two-factor (admin routes require it).
4. Admin → Integrations: enter the partner credentials (launch checklist §5).

### 7. Partner callbacks

| Service | URL on `https://<domain>` |
|---|---|
| Stripe webhook | `/api/v1/webhooks/stripe` |
| Stripe Connect webhook / redirect | `/api/v1/webhooks/stripe/connect` / `/api/v1/oauth/stripe/callback` |
| Escrow.com webhook | `/api/v1/webhooks/escrowcom/<ESCROW_WEBHOOK_TOKEN>` (`ESCROW_WEBHOOK_TOKEN_PREVIOUS` is also accepted while rotating; see `docs/runbooks/webhook-secret-rotation.md`) |
| Checkr webhook | `/api/v1/webhooks/checkr` |
| Resend webhook | `/api/v1/webhooks/resend` |
| GitHub App callback / webhook | `/github/callback` / `/api/v1/webhooks/github` |

Event lists are in the launch configuration checklist in `launch.md`. The
droplet's reserved IP is a fixed outbound address if a partner asks for an
allowlist.

## Before launch: test, then reset

With no staging, the production droplet is the test environment until launch.
Everything `launch.md` says to try "before launch" (the QA plan, the money-path
e2e, the load test, the pentest, the restore drill, the legal-publish
rehearsal) runs here, and then the database and bucket are wiped so real users
start clean.

**While testing:**

* Keep `waitlist_mode` on and the site out of search engines: in the Caddyfile
  add `header X-Robots-Tag "noindex"` inside the site block (remove it at go-live).
  Optionally add Caddy `basic_auth` too, with `@webhooks path /api/v1/webhooks/*`
  and `/api/v1/oauth/*` exempted so partner callbacks still arrive.
* Use **test credentials only**: Stripe test mode (Billing, Identity, Connect),
  a test GitHub App, Checkr's test key, and the Escrow.com **sandbox**. Because
  `APP_ENV=production`, Escrow.com defaults to the live API: set
  `ESCROW_API_BASE` to the sandbox base explicitly in Admin → Integrations.
* No real cards, bank accounts, identity documents or other people's data.
* Keep a note of every platform setting, catalog entry and email-template edit
  you decide on: the reset removes them.

**Go-live reset** (the day before opening, after the last test):

```bash
cd /srv/productexit
docker compose down
docker volume rm productexit_pgdata         # the whole database: users, deals, settings, integration keys
aws s3 rm s3://<name>-uploads --recursive --endpoint-url https://<region>.digitaloceanspaces.com
docker compose up -d                        # migrations run on an empty database
```

Delete the test dumps from the backup bucket too (`aws s3 rm s3://<name>-backups/prod/db/ --recursive …`): they hold test accounts only, but nothing needs them.

Then, in this order:

1. Sign up again as yourself and confirm the address, then
   `docker compose restart server`: `BOOTSTRAP_ADMIN_EMAIL` promotes you again
   because there is no admin. Turn on two-factor
   ([step 6](#6-first-start-and-first-admin)).
2. Admin → Integrations: **live** credentials (Stripe live, Escrow.com
   production with `ESCROW_API_BASE` empty or the live base, Checkr, the
   production GitHub App, Resend, Turnstile). Point each partner's webhooks at
   the same URLs with the new secrets.
3. Platform settings, billing catalog (synced to live Stripe) and email
   templates from your note.
4. Publish the counsel-approved legal versions. With no accounts yet they can
   take effect at once, with no re-acceptance and no 14-day notice
   (`runbooks/legal-publish.md`).
5. Remove the `noindex` header (and any `basic_auth`) from the Caddyfile and
   reload Caddy.
6. The launch-day steps in `launch.md` §7.

## Everyday deploys

There is no staging, so test a change before it reaches the droplet:

* `make dev` and the unit, integration and e2e tests as usual.
* The production images with demo data: `docker compose -f docker-compose.yml
  -f docker-compose.dev.yml -f docker-compose.smoke.yml up --build` (what CI's
  `csp-smoke` job runs).
* A change with a migration: restore the latest production dump on your laptop
  (the restore drill, `runbooks/backup-restore.md`), run the new API against it
  and check the migration's time and result. Delete the copy afterwards: it is
  real user data.
* Something risky (a partner integration, an OS or Postgres upgrade): create a
  throwaway droplet from the latest droplet backup or a fresh setup with test
  keys, try it, destroy it.

Then:

1. GitHub → Actions → **Build images** → run it on `main` (or a tag). Its
   summary shows the image tag and the commit.
2. On the droplet:

   ```bash
   cd /srv/productexit
   git fetch && git checkout <commit>      # compose files and scripts match the images
   # set IMAGE_TAG=production-<sha7> in .env
   sudo scripts/backup/cron.sh             # dump (and upload) before migrating
   docker compose pull && docker compose up -d
   docker compose ps && curl -fsS https://<domain>/health/ready
   docker image prune -f                   # the disk is small; keeps the running images
   ```

`pull` fetches the new images while the old containers keep serving, so the
outage is the restart (seconds), plus migration time. Background loops pick up
where they stopped: every loop is safe to re-run.

**Migrations must work with the previous release**, so you can roll back. Add
first, remove in a later release. Never run two deploys at once.

## Rollback

1. Put the previous `IMAGE_TAG` back in `.env`, `git checkout` its commit, then
   `docker compose pull && docker compose up -d`. Tags stay in the registry, so
   any earlier build can be redeployed. Applied migrations stay; the migrator
   ignores ones it doesn't know about.
2. Bad data: stop the API (`docker compose stop server`), restore the pre-deploy
   dump into a **new** database (see the backup runbook), point the API at it,
   start it. Files in Spaces are not rewound with it.

## Backups

The full procedure and the restore drill are in
[`runbooks/backup-restore.md`](runbooks/backup-restore.md). In short, a root
cron job on the droplet:

```bash
# /etc/cron.d/productexit-backup: daily at 03:15 UTC
15 3 * * * root /srv/productexit/scripts/backup/cron.sh >> /var/log/pe-backup.log 2>&1
```

`scripts/backup/cron.sh` loads `.env`, runs `backup.sh` against the database on
`127.0.0.1:5432`, uploads the dump, mirrors the uploads bucket, and keeps 3 days
of dumps locally. Add the backup bucket's settings to `.env`:

```bash
BACKUP_DEST=s3://<name>-backups/prod
BACKUP_S3_ENDPOINT=https://<backup region>.digitaloceanspaces.com
BACKUP_AWS_ACCESS_KEY_ID=
BACKUP_AWS_SECRET_ACCESS_KEY=
AWS_DEFAULT_REGION=us-east-1
```

Recovery point: up to 24 hours with a daily dump (plus the pre-deploy dumps).
Run it more often (every 6 hours) once there are funded deals, or move to
managed Postgres for point-in-time recovery.

## Operating it

* Health: `docker compose ps`, `https://<domain>/health/ready`. What to check,
  and how often, while there is no Sentry or Prometheus: `MONITORING.md`, "At
  launch".
* Logs: `docker compose logs --since 1h server` (JSON). Kept by the rotation in
  `daemon.json` (about 250 MB per container). Ship them elsewhere if you need
  longer retention.
* Restart the API: `docker compose restart server`. Changing `.env` needs
  `docker compose up -d`. A `VITE_*` value lives in the GitHub environment:
  change it there and build new images.
* Memory: `free -m` and `docker stats --no-stream`. Swap in steady use, or the
  memory alert firing, means it's time to resize to 2 GB (power off, Resize →
  CPU and RAM only, so you can size back down, power on). `GOMEMLIMIT` (default
  `700MiB` in `docker-compose.droplet.yml`, sized for the 2 GB droplet) makes
  the API's garbage collector work harder before the host swaps. On a 1 GB
  droplet set `GOMEMLIMIT=350MiB` in `.env`.
* Secrets: rotating `JWT_SECRET` breaks unsubscribe and share links and signs
  everyone out; changing `SETTINGS_ENCRYPTION_KEY` orphans saved integration
  credentials, connector keys and TOTP secrets.
* Disk: Postgres, images and logs share the droplet's disk. Alert at 80%
  (DigitalOcean monitoring alert policy).
* OS updates: unattended security upgrades; reboot in a quiet hour when
  `/var/run/reboot-required` exists. Containers come back (`restart:
  unless-stopped`).
* Cost, roughly, per month: droplet USD 6, its weekly backups about USD 1.20,
  Spaces USD 5 (one subscription covers both buckets, 250 GB). About **USD 12**
  in total. GHCR storage for private images comes out of the GitHub plan's
  packages allowance; prune old tags now and then.

## Verifying client IPs

Per-IP rate limits, login lockout and signup audit rows depend on the API seeing
the real client address. Before launch:

1. From a machine whose public address you know, send a failed login with a
   forged header:
   `curl -i -X POST https://<domain>/api/v1/auth/login -H 'Content-Type: application/json' -H 'X-Forwarded-For: 6.6.6.6' -d '{"email":"nobody@example.invalid","password":"x"}'`
2. Read the newest `audit_log` row (`login_failed`), or `legal_acceptances.ip`
   after a test signup
   (`docker compose exec postgres psql -U productexit -c '…'`). It must be your
   real address, not `6.6.6.6` and not a `172.x` address.
3. Repeat past the `login_ip` limit: you get `429 RATE_LIMITED`, and a second
   machine is not limited.
4. A `172.x` address means `TRUSTED_PROXIES` doesn't cover the Docker network
   (`docker network inspect productexit_default`); `6.6.6.6` is a bug: stop.

## Known limits

* One droplet: no failover, and a few seconds of downtime per deploy. A droplet
  or region outage takes the site down until it is restored from backups.
* Postgres has no point-in-time recovery or replica; the recovery point is the
  last dump.
* 1 GB of memory leaves little headroom: a burst of logins, PDF stamping or a
  large export can push the host into swap and slow every request. There is no
  room for Prometheus on the droplet (`MONITORING.md`).
* Deploys are by hand: run the workflow, then pull on the droplet.

## What is not verified

Confirm each on the droplet before launch (before the go-live reset):

* [ ] First start: certificate issued, `www` redirect, HSTS and the other
      headers present (`curl -sI https://<domain>`).
* [ ] Port 3000, 5432 and 8080 are not reachable from outside (`nc -vz <ip> 3000`
      from another machine).
* [ ] Spaces: upload, replace and delete an avatar, a logo and a gallery image;
      load a social preview image; restart the API and load them again.
* [ ] Data-room upload and download, and an account export.
* [ ] Email leaves the droplet (send a password reset) on the port you chose.
* [ ] Client IPs ([above](#verifying-client-ips)).
* [ ] A reboot brings everything back without help.
* [ ] Memory after a day of normal use, and during the load test (T-4): `free -m`
      shows swap barely used at rest.
* [ ] `docker compose pull` works with the read-only token, and a deploy and a
      rollback by `IMAGE_TAG` each work.
* [ ] The Escrow.com token appears in no log (`docker compose logs web | grep escrowcom`).
* [ ] `npm run test:e2e` (CSP) with `E2E_BASE_URL` set to the droplet.
* [ ] A backup, a restore drill and a rollback.

## Growing past one droplet

In roughly this order, as load or risk grows:

1. **A larger droplet** (2 GB, then 4 GB): resize in place, then add Prometheus
   and Alertmanager on it (`MONITORING.md`).
2. **Managed Postgres** (DigitalOcean Managed Databases): point-in-time
   recovery and standby nodes. Use its direct port, not the PgBouncer pool
   (loop leadership needs session locks), with `sslmode=verify-full`, and set
   `DATABASE_URL` in `.env`.
3. **A second API droplet behind a DigitalOcean Load Balancer.** Uploads are
   already in Spaces and loops already elect one leader per loop, so this needs
   no code change: add the load balancer's address range to `TRUSTED_PROXIES`
   and enable its PROXY protocol or `X-Forwarded-For` handling.
4. Or revisit the Cloudflare plan (`DEPLOYMENT-cloudflare.md`).
