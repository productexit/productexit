# Backup and restore

Status: tooling exists; **the restore drill has not been run yet and must be run before launch** (on a laptop: there is no staging).

## What is backed up
- Postgres: `pg_dump -Fc` of the whole database, with a `.sha256` file (`scripts/backup/backup.sh`).
- Object storage: the app uses one bucket (`S3_BUCKET`) for images, OG cache, data room and exports. List more names in `MIRROR_BUCKETS` if that changes.
- With `STORAGE_DRIVER=local` (what production uses) the uploads volume is copied to `BACKUP_DEST/files` instead, without deletes: avatars, logos, gallery images, the data room, exports and signed documents. The link-preview cache is left out. To restore, stop the API and `aws s3 sync` it back into the volume, owned by 65532:65532.
- Not in object storage: proof-of-funds and message attachments live in Postgres, so the dump covers them.

## Run a backup
On the droplet (`docs/DEPLOYMENT.md`), `scripts/backup/cron.sh` does it all: it loads `/srv/productexit/.env`, dumps the database (`DATABASE_URL` from `.env` when set, else the Postgres container through `127.0.0.1:5432`), uploads the dump to `BACKUP_DEST` and mirrors the uploads bucket. It first prunes local dumps older than 3 days, so failed nights can't pile them up, but always keeps the newest. It runs from cron daily:
```
sudo /srv/productexit/scripts/backup/cron.sh
```
`scripts/deploy/deploy.sh` runs it with `--dump-only` before every deploy: dump and upload, no mirror and no heartbeat ping. A failed dump or upload stops the deploy; a problem with the uploads bucket doesn't.

Anywhere else, call `backup.sh` directly:
```
DATABASE_URL=... BACKUP_DIR=/var/backups/pe \
BACKUP_DEST=s3://<name>-backups/prod BACKUP_S3_ENDPOINT=https://<region>.digitaloceanspaces.com \
BACKUP_AWS_ACCESS_KEY_ID=... BACKUP_AWS_SECRET_ACCESS_KEY=... \
S3_BUCKET=... S3_ENDPOINT=... S3_ACCESS_KEY_ID=... S3_SECRET_ACCESS_KEY=... \
scripts/backup/backup.sh
```
Without `BACKUP_DEST` it only writes the local dump. The mirror is copy-only: it never deletes a remote object. It lists both buckets and copies objects that are missing, differ in size, or were modified since they were copied (compared by the hour, so an object uploaded within the hour of a backup is copied once more the next night). Each goes through one temporary file that is removed straight away, and a copy that would leave less than 512 MB of disk free (`MIRROR_MIN_FREE_MB`) is refused. One failed copy doesn't stop the others, but the backup then exits non-zero.

Keep the backup bucket in another region with its own key that the API never sees, so a compromised app key cannot erase it. DigitalOcean droplet backups are an extra, not a substitute: they are crash-consistent disk images.

## Schedule to set
- Database dump: daily, plus before every migration deploy. Keep 14 daily and 8 weekly (lifecycle rule on the backup bucket).
- Bucket mirror: daily.
- Alert if no new dump appears in 26 hours: create a heartbeat check (any dead-man's-switch monitor, daily, 2 h grace) and put its URL in `BACKUP_PING_URL` in `.env`; `cron.sh` fetches it only after a full backup succeeded: dump, upload and mirror. A pre-deploy dump never pings, nor does a run with no `BACKUP_DEST` or no bucket to mirror.
- Recovery point with a daily dump is up to 24 hours; move to every 6 hours once deals are funded, or to managed Postgres with point-in-time recovery.
- Take the backup from a role with read-only access to the database.

## Restore drill (monthly, and once before launch)
1. Use a Postgres server that is not production: your laptop (`make db`, then download the dump and its `.sha256` from the backup bucket), or a throwaway droplet. There is no staging. Never the production droplet's Postgres: the drill would load it.
2. `RESTORE_ADMIN_URL=postgres://.../postgres BACKUP_DIR=... scripts/backup/restore-drill.sh`
   Non-local hosts need `--i-know-this-is-not-production`. The script verifies the checksum, restores into a uniquely named scratch database, prints table, user and product counts, and drops the scratch database.
3. Checklist:
   - [ ] checksum passed
   - [ ] restore finished with no errors
   - [ ] table count matches the source (`information_schema.tables`, schema `public`)
   - [ ] users and products counts are plausible against the source at dump time
   - [ ] start the API against the restored copy on your laptop (`make dev` with `DATABASE_URL` pointing at it) and sign in with a test account; delete the copy afterwards if it holds real user data
   - [ ] spot-check that a data-room file and a logo from the bucket mirror open
   - [ ] record elapsed time (this is the real recovery time) and the dump's age (the recovery point)
4. Note the result and date in the launch log in `docs/launch.md`.

## Real restore
Stop the API, restore into a new database with `pg_restore --no-owner -d <new>`, point `DATABASE_URL` at it (on the droplet: restore into a new database in the same container, `docker compose exec -T postgres pg_restore ...`, and set `DATABASE_URL` in `.env`), start the API (migrations check their checksums), then copy bucket objects back with `aws s3 sync`. Never restore over the live database.
