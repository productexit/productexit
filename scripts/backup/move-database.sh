#!/usr/bin/env bash
# Copies the whole database to another, empty Postgres database and checks the
# row count of every table (docs/runbooks/managed-postgres.md). The source is
# only read. Stop the API first for the real move: rows written during the copy
# are not carried over.
#
# Required: SOURCE_URL, TARGET_URL (a role that owns the target database)
# Optional: BACKUP_DIR   where the dump is kept (default /var/backups/pe)
set -euo pipefail

: "${SOURCE_URL:?SOURCE_URL is required}"
: "${TARGET_URL:?TARGET_URL is required}"
for c in psql pg_dump pg_restore; do
  command -v "$c" >/dev/null || { echo "$c not found" >&2; exit 1; }
done

query() { psql "$1" -X -qAt -v ON_ERROR_STOP=1 -c "$2"; }

tables="$(query "$TARGET_URL" "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")"
if [ "$tables" != 0 ]; then
  echo "the target already has $tables tables: refusing" >&2
  exit 1
fi

others="$(query "$SOURCE_URL" "SELECT count(*) FROM pg_stat_activity
  WHERE datname = current_database() AND backend_type = 'client backend' AND pid <> pg_backend_pid()")"
if [ "$others" != 0 ]; then
  echo "WARNING: $others other connections to the source. Fine for a rehearsal; for the real move, stop the API first."
fi

umask 077
dir="${BACKUP_DIR:-/var/backups/pe}"
mkdir -p "$dir"
work="$(mktemp -d "${TMPDIR:-/tmp}/pe-move.XXXXXX")"
trap 'rm -rf "$work"' EXIT
dump="$dir/move-$(date -u +%Y%m%dT%H%M%SZ).dump"

start="$SECONDS"
echo "dumping the source to $dump"
pg_dump -Fc --no-owner --no-privileges -f "$dump" "$SOURCE_URL"
echo "restoring into the target"
# One transaction: a failed restore leaves the target empty for another try.
pg_restore --no-owner --no-privileges --exit-on-error --single-transaction -d "$TARGET_URL" "$dump"
# Without the warnings about system tables only a superuser may analyze.
query "$TARGET_URL" "SET client_min_messages = error; ANALYZE"

counts="SELECT tablename, (xpath('/row/c/text()',
    query_to_xml(format('SELECT count(*) AS c FROM public.%I', tablename), false, true, '')))[1]
  FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename COLLATE \"C\""
query "$SOURCE_URL" "$counts" >"$work/source"
query "$TARGET_URL" "$counts" >"$work/target"
echo "took $((SECONDS - start)) seconds"
if ! diff "$work/source" "$work/target"; then
  echo "row counts differ (< source, > target): don't switch, unless this is a rehearsal and the API was running" >&2
  exit 1
fi
echo "OK: $(wc -l <"$work/source" | tr -d ' ') tables, every row count matches"
