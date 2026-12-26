# Move to managed Postgres

Done on 2026-12-26: 8 seconds of downtime, 18 MB. Kept for going back and for the cleanup at the end.

Moves production from the Postgres container on the droplet to the DigitalOcean cluster `productexit` (Postgres 16, 1 GB, sfo3, the droplet's private network). The site is down from step 3.2 to step 3.5: about the time the rehearsal takes, plus a restart.

What the cluster has: a database `productexit` and an empty `productexit_rehearsal`, both owned by the role `productexit`. Only the droplet may connect. The API uses the **private hostname and port 25060**, never a PgBouncer pool (loop leadership needs session locks).

The commit with `docker-compose.managed-db.yml` must be deployed first. It changes nothing until `COMPOSE_FILE` names the overlay.

## 1. Put the connection details on the droplet

From a computer with `doctl`. This prints no password:

```bash
C=2a755a41-ea35-4b73-ba00-b24f71b86b23
D=<user>@<droplet>
doctl databases get-ca $C -o json | jq -r '.certificate' | base64 --decode | ssh $D 'sudo mkdir -p /etc/productexit && sudo tee /etc/productexit/db-ca.crt >/dev/null && sudo chmod 644 /etc/productexit/db-ca.crt'
HOST=$(doctl databases get $C -o json | jq -r '(.[0] // .).private_connection.host')
PASS=$(doctl databases user get $C productexit --show -o json | jq -r '(.[0] // .).password')
printf 'MANAGED_URL="postgres://productexit:%s@%s:25060/productexit?sslmode=verify-full&sslrootcert=/etc/productexit/db-ca.crt"\n' "$PASS" "$HOST" | ssh $D 'umask 077; cat > ~/managed-db.env'
unset PASS
```

## 2. Rehearse (the site stays up)

On the droplet:

```bash
cd /srv/productexit
. ~/managed-db.env
SOURCE_URL="$(bash -c '. ./.env; echo "postgres://productexit:$POSTGRES_PASSWORD@127.0.0.1:5432/productexit?sslmode=disable"')"
export SOURCE_URL
BACKUP_DIR=~/db-move TARGET_URL="${MANAGED_URL/\/productexit\?//productexit_rehearsal?}" scripts/backup/move-database.sh
```

It prints how long it took. Small differences in busy tables (sessions, views, rate limits) are normal while the API runs. An error is not. Then delete the copy, which holds real user data. From the computer with `doctl`:

```bash
doctl databases db delete $C productexit_rehearsal
```

## 3. Switch

At a quiet hour, not near 03:15 UTC (the nightly backup).

1. Stop deploys: `gh workflow disable deploy.yml`, and check none is running.
2. On the droplet, in the shell from step 2: `docker compose stop server`.
3. Copy, then go on **only if it ends with `OK`**:
   ```bash
   BACKUP_DIR=~/db-move TARGET_URL="$MANAGED_URL" scripts/backup/move-database.sh
   ```
4. Edit `.env` (keep a copy: `cp -p .env ~/env-before-move`):
   - add `DATABASE_URL="..."`, the value of `MANAGED_URL`, **in double quotes**
   - append `:docker-compose.managed-db.yml` to `COMPOSE_FILE`
   - keep `POSTGRES_PASSWORD`: the prod overlay still requires it, and going back needs it
5. `docker compose up -d && docker compose restart web` (nginx looks up the API's address only when it starts), then `curl -fsS http://127.0.0.1:3000/health/ready`.
6. `docker stop productexit-postgres-1`. Keep the container and its volume.

## 4. Check

- [ ] `docker compose logs --since 5m server` has no `leader connection failed` and no database errors, and shows `leading background loop`
- [ ] sign in, open a listing, open a message with an attachment
- [ ] `sudo scripts/backup/cron.sh --dump-only` works (it now dumps the managed database)
- [ ] `gh workflow enable deploy.yml`, then the next deploy succeeds
- [ ] the next morning, the backup heartbeat arrived

## Going back

Before anyone has written to the new database: `docker start productexit-postgres-1`, put `~/env-before-move` back as `.env`, `docker compose up -d && docker compose restart web`. After that the old copy is out of date: anything written since the switch would be lost, so copy it back with `move-database.sh` into a new, empty database in the container.

Don't roll back to a release from before `docker-compose.managed-db.yml` existed: `COMPOSE_FILE` would name a missing file.

## Afterwards

After two good weeks, delete what still holds user data on the droplet: `~/db-move`, `~/managed-db.env`, `~/env-before-move`, the old container, and the volume `productexit_pgdata` (this cannot be undone).
