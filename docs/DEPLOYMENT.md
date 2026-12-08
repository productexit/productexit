# Deploying to a DigitalOcean droplet

Launch runs on **one DigitalOcean droplet** with Docker Compose: the same images
as `docker-compose.yml` + `docker-compose.prod.yml`, Caddy on the host for TLS,
Postgres in a container on the droplet, and uploads in a DigitalOcean Spaces
bucket. Scale later (see [Growing past one droplet](#growing-past-one-droplet)).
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
| Compute | One droplet, Ubuntu 24.04 LTS, at least **4 GB RAM / 2 vCPU** (Basic, about USD 24/month). Staging: a separate 2 GB droplet with swap. | Images are built on the droplet (Go and Vite builds need the memory). All background loops run in the one API process. |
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
uses `10.x`). Check it in staging (O-3, [below](#verifying-client-ips)).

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
   security upgrades on (`sudo dpkg-reconfigure unattended-upgrades`), and 2 GB
   of swap on the staging droplet.

### 2. Software

```bash
# Docker Engine and the compose plugin (2.24.4 or later: the overlay uses !override)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# Caddy (https://caddyserver.com/docs/install#debian-ubuntu-raspbian), then:
sudo apt install -y postgresql-client-16 awscli git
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

### 4. Code and `.env`

```bash
sudo mkdir -p /srv/productexit && sudo chown $USER /srv/productexit
git clone <repo> /srv/productexit && cd /srv/productexit
git checkout <release tag>
touch .env && chmod 600 .env
```

`.env` (beside `docker-compose.yml`). `COMPOSE_FILE` makes plain
`docker compose` use the prod overlay, so every command below is short:

```bash
COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml

# Core (startup refuses weak or shipped values in production)
POSTGRES_PASSWORD=          # openssl rand -hex 32  (applied only when pgdata is first created)
JWT_SECRET=                 # openssl rand -base64 48
SETTINGS_ENCRYPTION_KEY=    # openssl rand -base64 48, different from JWT_SECRET
PUBLIC_WEB_ORIGIN=https://<domain>
TRUSTED_PROXIES=172.16.0.0/12

# Uploads
STORAGE_DRIVER=s3
S3_ENDPOINT=https://<region>.digitaloceanspaces.com
S3_REGION=us-east-1         # Spaces accepts this for request signing
S3_BUCKET=<name>-uploads
S3_ACCESS_KEY_ID=
S3_SECRET_ACCESS_KEY=

# Email: needed before the first admin signs up
SMTP_HOST=smtp.resend.com
SMTP_PORT=2587              # see the note below
SMTP_USERNAME=resend
SMTP_PASSWORD=
EMAIL_FROM=Product Exit <hello@<domain>>
BOOTSTRAP_ADMIN_EMAIL=      # set after you have signed up and confirmed (step 6)

# Bot checks: production answers 503 on signup and login without them
TURNSTILE_SITE_KEY=
TURNSTILE_SECRET_KEY=

# Monitoring (docs/MONITORING.md)
SENTRY_DSN=
SENTRY_ENVIRONMENT=production
METRICS_TOKEN=              # openssl rand -base64 48

# Built into the SPA: rebuild the web image after changing these
VITE_SENTRY_DSN=
VITE_SENTRY_ENVIRONMENT=production
VITE_PLAUSIBLE_DOMAIN=<domain>
```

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
docker compose up --build -d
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

## Everyday deploys

Deploy the same tag to staging first.

```bash
cd /srv/productexit
git fetch --tags && git checkout <tag>
sudo scripts/backup/cron.sh          # dump (and upload) before migrating
docker compose up --build -d
docker compose ps && curl -fsS https://<domain>/health/ready
```

`up --build` builds both images first and then replaces the containers, so the
outage is the restart (seconds), plus migration time. Background loops pick up
where they stopped: every loop is safe to re-run.

**Migrations must work with the previous release**, so you can roll back. Add
first, remove in a later release. Never run two deploys at once.

## Rollback

1. `git checkout <previous tag> && docker compose up --build -d`. Applied
   migrations stay; the migrator ignores ones it doesn't know about.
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

* Health: `docker compose ps`, `https://<domain>/health/ready`. Error tracking,
  metrics and alerts: `MONITORING.md`.
* Logs: `docker compose logs --since 1h server` (JSON). Kept by the rotation in
  `daemon.json` (about 250 MB per container). Ship them elsewhere if you need
  longer retention.
* Restart the API: `docker compose restart server`. Changing `.env` needs
  `docker compose up -d` (and `--build` for a `VITE_*` value).
* Secrets: rotating `JWT_SECRET` breaks unsubscribe and share links and signs
  everyone out; changing `SETTINGS_ENCRYPTION_KEY` orphans saved integration
  credentials, connector keys and TOTP secrets.
* Disk: Postgres, images and logs share the droplet's disk. Alert at 80%
  (DigitalOcean monitoring alert policy).
* OS updates: unattended security upgrades; reboot in a quiet hour when
  `/var/run/reboot-required` exists. Containers come back (`restart:
  unless-stopped`).
* Cost, roughly: droplet USD 24, its backups USD 5 to 7, Spaces USD 5 per bucket
  allowance, per month.

## Verifying client IPs

Per-IP rate limits, login lockout and signup audit rows depend on the API seeing
the real client address. In staging:

1. From a machine whose public address you know, send a failed login with a
   forged header:
   `curl -i -X POST https://<staging>/api/v1/auth/login -H 'Content-Type: application/json' -H 'X-Forwarded-For: 6.6.6.6' -d '{"email":"nobody@example.invalid","password":"x"}'`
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
* Images are built on the production droplet, which uses its CPU during a
  deploy. Building in CI and pulling from a registry is the next step.

## What is not verified

Confirm each in staging, then production:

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
* [ ] The Escrow.com token appears in no log (`docker compose logs web | grep escrowcom`).
* [ ] `npm run test:e2e` (CSP) with `E2E_BASE_URL` set to staging.
* [ ] A backup, a restore drill and a rollback.

## Growing past one droplet

In roughly this order, as load or risk grows:

1. **Managed Postgres** (DigitalOcean Managed Databases): point-in-time
   recovery and standby nodes. Use its direct port, not the PgBouncer pool
   (loop leadership needs session locks), with `sslmode=verify-full`, and set
   `DATABASE_URL` in `.env`.
2. **Build images in CI**, push to a registry, pull on the droplet.
3. **A second API droplet behind a DigitalOcean Load Balancer.** Uploads are
   already in Spaces and loops already elect one leader per loop, so this needs
   no code change: add the load balancer's address range to `TRUSTED_PROXIES`
   and enable its PROXY protocol or `X-Forwarded-For` handling.
4. Or revisit the Cloudflare plan (`DEPLOYMENT-cloudflare.md`).
