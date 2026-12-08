#!/usr/bin/env bash
# Nightly backup on the single-droplet deployment (docs/DEPLOYMENT.md).
# Loads /srv/productexit/.env (or PE_ROOT/.env), dumps the Postgres container
# through its loopback port, uploads the dump and mirrors the uploads bucket
# with backup.sh, then prunes local dumps.
# The .env must also hold BACKUP_DEST, BACKUP_S3_ENDPOINT,
# BACKUP_AWS_ACCESS_KEY_ID and BACKUP_AWS_SECRET_ACCESS_KEY (the backup bucket's
# own key, not the API's). Optional: BACKUP_PING_URL, a dead-man's-switch URL
# (any heartbeat monitor) fetched only after a successful backup, so a missing
# ping means the backup failed or didn't run.
set -euo pipefail

root="${PE_ROOT:-/srv/productexit}"
set -a
# shellcheck disable=SC1091
. "$root/.env"
set +a

: "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD missing from .env}"
export DATABASE_URL="postgres://productexit:${POSTGRES_PASSWORD}@127.0.0.1:5432/productexit?sslmode=disable"
export BACKUP_DIR="${BACKUP_DIR:-/var/backups/pe}"

"$root/scripts/backup/backup.sh"

find "$BACKUP_DIR" -name 'productexit-*' -mtime +"${BACKUP_KEEP_DAYS:-3}" -delete

if [ -n "${BACKUP_PING_URL:-}" ]; then
  curl -fsS -m 10 --retry 3 -o /dev/null "$BACKUP_PING_URL" || echo "backup ok, but the ping failed" >&2
fi
