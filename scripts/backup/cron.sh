#!/usr/bin/env bash
# Nightly backup on the single-droplet deployment (docs/DEPLOYMENT.md).
# Loads /srv/productexit/.env (or PE_ROOT/.env), prunes old local dumps, dumps
# the database, uploads the dump and copies the uploads (the bucket, or the local
# volume unless STORAGE_DRIVER=s3) with backup.sh.
# The database is DATABASE_URL from .env (a managed one), or else the Postgres
# container through its loopback port.
#
#   cron.sh               the nightly backup
#   cron.sh --dump-only   dump and upload only: what scripts/deploy/deploy.sh
#                         runs before a deploy. Never pings.
#
# The .env must also hold BACKUP_DEST, BACKUP_S3_ENDPOINT,
# BACKUP_AWS_ACCESS_KEY_ID and BACKUP_AWS_SECRET_ACCESS_KEY (the backup bucket's
# own key, not the API's). Optional: BACKUP_PING_URL, a dead-man's-switch URL
# (any heartbeat monitor) fetched only after a full backup (dump, upload and
# mirror) succeeded, so a missing ping means it failed or didn't run.
set -euo pipefail
# Dumps hold user data: only root may read them.
umask 077

mode="${1:-}"
case "$mode" in "" | --dump-only) ;; *) echo "usage: cron.sh [--dump-only]" >&2; exit 2 ;; esac

# cron's PATH lacks /snap/bin, where the aws CLI is installed.
export PATH="$PATH:/usr/local/bin:/snap/bin"

root="${PE_ROOT:-/srv/productexit}"
# Only .env chooses the database, as it does for the API.
unset DATABASE_URL
set -a
# shellcheck disable=SC1091
. "$root/.env"
set +a

if [ -z "${DATABASE_URL:-}" ]; then
  : "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD missing from .env}"
  export DATABASE_URL="postgres://productexit:${POSTGRES_PASSWORD}@127.0.0.1:5432/productexit?sslmode=disable"
fi
export BACKUP_DIR="${BACKUP_DIR:-/var/backups/pe}"
if [ "${STORAGE_DRIVER:-local}" != s3 ]; then
  export LOCAL_UPLOADS_DIR="${LOCAL_UPLOADS_DIR:-/var/lib/docker/volumes/productexit_uploads/_data}"
fi

# Prune first, so it happens however the backup ends and frees space for the new
# dump. The newest dump always stays, even when dumps have been failing for days.
mkdir -p "$BACKUP_DIR"
newest="$(find "$BACKUP_DIR" -maxdepth 1 -name 'productexit-*.dump' | sort | tail -n 1)"
find "$BACKUP_DIR" -maxdepth 1 -name 'productexit-*' -mtime +"${BACKUP_KEEP_DAYS:-3}" \
  ! -path "$newest" ! -path "$newest.sha256" -delete || echo "pruning old dumps failed" >&2

"$root/scripts/backup/backup.sh" ${mode:+"$mode"}

if [ "$mode" = --dump-only ] || [ -z "${BACKUP_PING_URL:-}" ]; then
  exit 0
fi
if [ -z "${BACKUP_DEST:-}" ] || [ -z "${LOCAL_UPLOADS_DIR:-}${MIRROR_BUCKETS:-${S3_BUCKET:-}}" ]; then
  echo "no ping: without BACKUP_DEST and S3_BUCKET (or MIRROR_BUCKETS) this was not a full backup" >&2
  exit 0
fi
curl -fsS -m 10 --retry 3 -o /dev/null "$BACKUP_PING_URL" || echo "backup ok, but the ping failed" >&2
