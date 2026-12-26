#!/usr/bin/env bash
# Tests cron.sh and backup.sh with stand-ins for pg_dump, curl and the aws CLI,
# where a bucket is a directory (no database, no network).
# Run: scripts/backup/test-backup.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/root/scripts" "$tmp/work"
ln -s "$here" "$tmp/root/scripts/backup"
s3="$tmp/s3" dumps="$tmp/dumps" log="$tmp/log" out="$tmp/out"

stub() { { echo '#!/usr/bin/env bash'; cat; } >"$tmp/bin/$1"; chmod +x "$tmp/bin/$1"; }
stub pg_dump <<'S'
echo "pg_dump ${*: -1}" >>"$LOG"
while [ "$1" != -f ]; do shift; done
echo dump >"$2"
[ "$DUMP_FAILS" = 0 ]
S
stub curl <<'S'
echo ping >>"$LOG"
S
# FAILS is a pattern of aws commands that fail.
stub aws <<'S'
echo "$AWS_ACCESS_KEY_ID $*" >>"$LOG"
[ "$1" = --endpoint-url ] && shift 2
case "$*" in $FAILS) echo "fatal error: stub failure" >&2; exit 1 ;; esac
path() { case "$1" in s3://*) echo "$S3/${1#s3://}" ;; *) echo "$1" ;; esac; }
case "$1 $2" in
  "s3 cp")
    from="$(path "$3")" to="$(path "$4")"
    [ -f "$from" ] || { echo "fatal error: An error occurred (404) when calling the HeadObject operation" >&2; exit 1; }
    mkdir -p "$(dirname "$to")"; cp "$from" "$to" ;;
  "s3 sync")
    to="$(path "$4")"; mkdir -p "$to"; cp -R "$3/." "$to" ;;
  "s3api list-objects-v2")
    bucket="$4" prefix=""
    [ "$5" = --prefix ] && prefix="$6"
    cd "$S3/$bucket"
    found="$(find . -type f | sed 's|^\./||' | grep "^$prefix" || true)"
    [ -n "$found" ] || { echo None; exit 0; }
    while IFS= read -r key; do
      printf '%s\t%s\t%s\n' "$(wc -c <"$key" | tr -d ' ')" "$(date -u -r "$key" +%Y-%m-%dT%H:%M:%S+00:00)" "$key"
    done <<<"$found"
    [ -z "$GONE" ] || printf '5\t2020-01-01T00:00:00+00:00\t%s\n' "$GONE" ;;
  *) echo "unexpected aws $*" >&2; exit 1 ;;
esac
S

fails=0
reset() {
  rm -rf "$s3" "$dumps"
  mkdir -p "$s3/up/logos" "$s3/up/dataroom" "$s3/bak" "$dumps"
  printf 'logo1' >"$s3/up/logos/a b.png"
  printf 'file' >"$s3/up/dataroom/1"
  cat >"$tmp/root/.env" <<ENV
POSTGRES_PASSWORD=x
STORAGE_DRIVER=s3
BACKUP_DEST=s3://bak/prod
BACKUP_S3_ENDPOINT=https://backup.invalid
BACKUP_AWS_ACCESS_KEY_ID=backup-key
BACKUP_AWS_SECRET_ACCESS_KEY=x
S3_BUCKET=up
S3_ENDPOINT=https://uploads.invalid
S3_ACCESS_KEY_ID=uploads-key
S3_SECRET_ACCESS_KEY=x
BACKUP_PING_URL=https://ping.invalid
ENV
}
# run <name> <expected exit> [VAR=value...] [-- cron.sh arguments]
run() {
  local name="$1" want="$2" got=0
  shift 2
  local -a vars=()
  while [ $# -gt 0 ] && [ "$1" != -- ]; do vars+=("$1"); shift; done
  [ $# -eq 0 ] || shift
  : >"$log"
  env PATH="$tmp/bin:$PATH" LOG="$log" S3="$s3" PE_ROOT="$tmp/root" BACKUP_DIR="$dumps" \
    TMPDIR="$tmp/work" DUMP_FAILS=0 FAILS=none GONE='' MIRROR_MIN_FREE_MB=1 "${vars[@]+"${vars[@]}"}" \
    "$tmp/root/scripts/backup/cron.sh" "$@" >"$out" 2>&1 || got=$?
  echo "$name"
  [ "$got" = "$want" ] || fail "exit $got, want $want"
  [ -z "$(ls -A "$tmp/work")" ] || fail "left files in the staging directory"
  [ -z "$(find "$dumps" -name '*.partial')" ] || fail "left a partial dump"
}
fail() { echo "  FAIL: $*"; sed 's/^/    /' "$out" "$log"; fails=$((fails + 1)); }
ok() { "$@" || fail "$*"; }
has() { grep -qF -- "$2" "$1" || fail "no \"$2\" in $(basename "$1")"; }
hasnt() { if grep -qF -- "$2" "$1"; then fail "unexpected \"$2\" in $(basename "$1")"; fi; }
mirror="$s3/bak/prod/mirror/up"

reset
run "first backup: dump, mirror, ping" 0
ok cmp "$s3/up/logos/a b.png" "$mirror/logos/a b.png"
ok cmp "$s3/up/dataroom/1" "$mirror/dataroom/1"
ok test -n "$(ls "$s3/bak/prod/db/"*.sha256)"
has "$log" ping
has "$log" "pg_dump postgres://productexit:x@127.0.0.1:5432/productexit?sslmode=disable"
has "$log" "uploads-key --endpoint-url https://uploads.invalid s3 cp s3://up/"
has "$log" "backup-key --endpoint-url https://backup.invalid s3 cp"

# Uploaded at 01:00, copied at 03:00.
touch -t 202601010100 "$s3/up/logos/a b.png" "$s3/up/dataroom/1"
touch -t 202601010300 "$mirror/logos/a b.png" "$mirror/dataroom/1"
run "nothing changed: no copies" 0
hasnt "$log" "cp s3://up"

printf 'logo2' >"$s3/up/logos/a b.png"
rm "$s3/up/dataroom/1"
run "same size, newer: copied; deleted at the source: kept" 0
ok cmp "$s3/up/logos/a b.png" "$mirror/logos/a b.png"
ok test -f "$mirror/dataroom/1"
hasnt "$log" " rm "

printf 'longer logo' >"$s3/up/logos/a b.png"
touch -t 202601010100 "$s3/up/logos/a b.png"
run "another size: copied" 0
ok cmp "$s3/up/logos/a b.png" "$mirror/logos/a b.png"

reset
run "an object deleted since the listing is not a failure" 0 GONE=exports/x.zip
has "$log" ping

reset
run "one copy fails: the rest are copied, no ping" 1 FAILS='s3 cp s3://up/dataroom/1 *'
ok test -f "$mirror/logos/a b.png"
hasnt "$log" ping

run "an upload to the mirror fails" 1 FAILS='s3 cp * s3://bak/prod/mirror/*'
hasnt "$log" ping
run "listing the source fails" 1 FAILS='s3api * --bucket up *'
hasnt "$log" ping
run "listing the mirror fails: not taken for empty" 1 FAILS='s3api * --bucket bak *'
hasnt "$log" "cp s3://up"
run "no disk space for a copy" 1 MIRROR_MIN_FREE_MB=999999999
hasnt "$log" "cp s3://up"

reset
run "--dump-only: uploads the dump, no mirror, no ping" 0 -- --dump-only
ok test -n "$(ls "$s3/bak/prod/db/"*.dump)"
hasnt "$log" s3api
hasnt "$log" ping
run "--dump-only ignores a broken uploads bucket" 0 FAILS='*//up*' -- --dump-only
run "--dump-only: a failed dump fails" 1 DUMP_FAILS=1 -- --dump-only
run "--dump-only: a failed upload fails" 1 FAILS='s3 cp *' -- --dump-only
run "unknown option" 2 -- --dump

grep -v BACKUP_DEST "$tmp/root/.env" >"$tmp/env" && cp "$tmp/env" "$tmp/root/.env"
run "no BACKUP_DEST: local dump, no ping" 0
hasnt "$log" ping

reset
run "a database from the caller's environment is ignored" 0 DATABASE_URL=postgres://other.invalid/x
has "$log" "pg_dump postgres://productexit:x@127.0.0.1:5432/"

ok test -z "$(find "$dumps" -type f -perm +044 2>/dev/null || find "$dumps" -type f -perm /044)"

reset
sed -e 's/^STORAGE_DRIVER=.*/STORAGE_DRIVER=local/' -e '/^S3_/d' "$tmp/root/.env" >"$tmp/env" && cp "$tmp/env" "$tmp/root/.env"
mkdir -p "$tmp/uploads/dataroom/executed" && echo signed >"$tmp/uploads/dataroom/executed/a.pdf"
run "local uploads: copied without deletes, then ping" 0 LOCAL_UPLOADS_DIR="$tmp/uploads"
ok cmp "$tmp/uploads/dataroom/executed/a.pdf" "$s3/bak/prod/files/dataroom/executed/a.pdf"
has "$log" "backup-key --endpoint-url https://backup.invalid s3 sync $tmp/uploads s3://bak/prod/files/"
hasnt "$log" --delete
has "$log" ping
run "local uploads: a failed copy fails, no ping" 1 LOCAL_UPLOADS_DIR="$tmp/uploads" FAILS='s3 sync *'
hasnt "$log" ping
run "local uploads: a missing directory fails, no ping" 1 LOCAL_UPLOADS_DIR="$tmp/none"
hasnt "$log" ping
run "local uploads: --dump-only leaves them alone" 0 LOCAL_UPLOADS_DIR="$tmp/uploads" -- --dump-only
hasnt "$log" "s3 sync"

reset
managed='postgres://u:p@db.invalid:25060/productexit?sslmode=verify-full&sslrootcert=/etc/productexit/db-ca.crt'
sed '/^POSTGRES_PASSWORD=/d' "$tmp/root/.env" >"$tmp/env" && cp "$tmp/env" "$tmp/root/.env"
printf 'DATABASE_URL="%s"\n' "$managed" >>"$tmp/root/.env"
run "DATABASE_URL in .env: dumps the managed database" 0
has "$log" "pg_dump $managed"
hasnt "$log" 127.0.0.1

reset
for f in productexit-20250101T000000Z.dump productexit-20250102T000000Z.dump; do
  echo x >"$dumps/$f"; echo x >"$dumps/$f.sha256"
  touch -t 202501020000 "$dumps/$f" "$dumps/$f.sha256"
done
run "a failed night still prunes, but keeps the newest dump" 1 DUMP_FAILS=1
ok test ! -e "$dumps/productexit-20250101T000000Z.dump"
ok test ! -e "$dumps/productexit-20250101T000000Z.dump.sha256"
ok test -e "$dumps/productexit-20250102T000000Z.dump"
ok test -e "$dumps/productexit-20250102T000000Z.dump.sha256"

[ "$fails" = 0 ] || { echo "$fails failed"; exit 1; }
echo "backup: all passed"
