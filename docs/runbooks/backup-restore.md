# Backup and restore

Status: tooling exists; **the restore drill has not been run yet and must be run in staging before launch.**

## What is backed up
- Postgres: `pg_dump -Fc` of the whole database, with a `.sha256` file (`scripts/backup/backup.sh`).
- Object storage: the app uses one bucket (`S3_BUCKET`) for images, OG cache, data room and exports. List more names in `MIRROR_BUCKETS` if that changes.
- Not in object storage: proof-of-funds and message attachments live in Postgres, so the dump covers them.

## Run a backup
```
DATABASE_URL=... BACKUP_DIR=/var/backups/pe \
BACKUP_DEST=s3://pe-backups/prod BACKUP_S3_ENDPOINT=https://<account>.r2.cloudflarestorage.com \
BACKUP_AWS_ACCESS_KEY_ID=... BACKUP_AWS_SECRET_ACCESS_KEY=... \
S3_BUCKET=... S3_ENDPOINT=... S3_ACCESS_KEY_ID=... S3_SECRET_ACCESS_KEY=... \
scripts/backup/backup.sh
```
Without `BACKUP_DEST` it only writes the local dump. The mirror uses `aws s3 sync` without `--delete`, so remote objects are never removed. Keep the backup bucket in a different account or with versioning and object lock so a compromised app key cannot erase it.

## Schedule to set
- Database dump: daily, plus before every migration deploy. Keep 14 daily and 8 weekly (lifecycle rule on the backup bucket).
- Bucket mirror: daily.
- Alert if no new dump appears in 26 hours.
- Take the backup from a role with read-only access to the database.

## Restore drill (monthly, and once before launch)
1. Use a Postgres server that is not production (staging or local).
2. `RESTORE_ADMIN_URL=postgres://.../postgres BACKUP_DIR=... scripts/backup/restore-drill.sh`
   Non-local hosts need `--i-know-this-is-not-production`. The script verifies the checksum, restores into a uniquely named scratch database, prints table, user and product counts, and drops the scratch database.
3. Checklist:
   - [ ] checksum passed
   - [ ] restore finished with no errors
   - [ ] table count matches the source (`information_schema.tables`, schema `public`)
   - [ ] users and products counts are plausible against the source at dump time
   - [ ] start the API against a restored copy in staging and sign in with a test account
   - [ ] spot-check that a data-room file and a logo from the bucket mirror open
   - [ ] record elapsed time (this is the real recovery time) and the dump's age (the recovery point)
4. Note the result and date in the launch log in `docs/launch.md`.

## Real restore
Stop the API, restore into a new database with `pg_restore --no-owner -d <new>`, point `DATABASE_URL` at it, start the API (migrations check their checksums), then copy bucket objects back with `aws s3 sync`. Never restore over the live database.
