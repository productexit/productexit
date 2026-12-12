#!/usr/bin/env bash
# Restore drill: restore the newest dump into a scratch database, sanity-check it, drop it.
# Required: RESTORE_ADMIN_URL  connection URL of the Postgres server to restore INTO
#           (a database such as "postgres" on that server; the scratch DB is created beside it).
# Optional: BACKUP_DIR (default ./backups), SOURCE_DATABASE_URL (only compared, never connected to)
# Flags:    --i-know-this-is-not-production   required when the host does not look local/staging
set -euo pipefail

ack=0
for a in "$@"; do
  case "$a" in
    --i-know-this-is-not-production) ack=1 ;;
    *) echo "unknown argument: $a" >&2; exit 2 ;;
  esac
done

: "${RESTORE_ADMIN_URL:?RESTORE_ADMIN_URL is required}"
for c in psql pg_restore createdb dropdb; do
  command -v "$c" >/dev/null || { echo "$c not found" >&2; exit 1; }
done

# Refuse the source database and anything that looks like production.
if [ -n "${SOURCE_DATABASE_URL:-}" ] && [ "$SOURCE_DATABASE_URL" = "$RESTORE_ADMIN_URL" ]; then
  echo "RESTORE_ADMIN_URL equals SOURCE_DATABASE_URL: refusing" >&2; exit 1
fi
if [ "${APP_ENV:-}" = "production" ]; then
  echo "APP_ENV=production: refusing" >&2; exit 1
fi
hostpart="${RESTORE_ADMIN_URL#*@}"; hostpart="${hostpart%%[/?]*}"
case "$RESTORE_ADMIN_URL" in
  *prod*) echo "target URL mentions prod: refusing" >&2; exit 1 ;;
esac
case "$hostpart" in
  localhost*|127.0.0.1*|\[::1\]*|db*|postgres*) ;;
  *) if [ "$ack" -ne 1 ]; then
       echo "host '$hostpart' is not clearly local: pass --i-know-this-is-not-production to confirm it is NOT production" >&2
       exit 1
     fi ;;
esac

dir="${BACKUP_DIR:-./backups}"
# shellcheck disable=SC2012  # our own file names; ls sorts by time
dump="$(ls -1t "$dir"/productexit-*.dump 2>/dev/null | head -n1 || true)"
[ -n "$dump" ] || { echo "no dump found in $dir" >&2; exit 1; }
echo "restoring $dump"

if [ -f "$dump.sha256" ]; then
  if command -v sha256sum >/dev/null; then (cd "$dir" && sha256sum -c "$(basename "$dump").sha256")
  else (cd "$dir" && shasum -a 256 -c "$(basename "$dump").sha256"); fi
else
  echo "no .sha256 file next to the dump: refusing" >&2; exit 1
fi

scratch="pe_restore_drill_$(date -u +%Y%m%d%H%M%S)_$$"
# Build a URL for the scratch database: swap the database name in the admin URL.
base="${RESTORE_ADMIN_URL%%\?*}"; query=""
[ "$base" != "$RESTORE_ADMIN_URL" ] && query="?${RESTORE_ADMIN_URL#*\?}"
scratch_url="${base%/*}/$scratch$query"

cleanup() {
  echo "dropping scratch database $scratch"
  psql "$RESTORE_ADMIN_URL" -qAt -c "DROP DATABASE IF EXISTS \"$scratch\" WITH (FORCE)" || echo "WARNING: could not drop $scratch; drop it by hand" >&2
}
psql "$RESTORE_ADMIN_URL" -qAt -c "CREATE DATABASE \"$scratch\""
trap cleanup EXIT

pg_restore --no-owner --no-privileges --exit-on-error -d "$scratch_url" "$dump"

tables="$(psql "$scratch_url" -qAt -c "SELECT count(*) FROM information_schema.tables WHERE table_schema='public'")"
users="$(psql "$scratch_url" -qAt -c "SELECT count(*) FROM users")"
products="$(psql "$scratch_url" -qAt -c "SELECT count(*) FROM products")"
echo "tables=$tables users=$users products=$products"
[ "$tables" -gt 0 ] || { echo "FAIL: no tables restored" >&2; exit 1; }
echo "restore drill OK"
