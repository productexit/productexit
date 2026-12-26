#!/usr/bin/env bash
# Product Exit backup: pg_dump (custom format) + sha256, optional upload and bucket mirror.
# Required: DATABASE_URL
# Optional:
#   BACKUP_DIR              local output dir (default ./backups)
#   BACKUP_DEST             s3://bucket/prefix to upload the dump to (needs aws CLI)
#   BACKUP_S3_ENDPOINT      endpoint override for the destination (e.g. R2 backup bucket)
#   BACKUP_AWS_ACCESS_KEY_ID / BACKUP_AWS_SECRET_ACCESS_KEY  destination credentials
#   MIRROR_BUCKETS          space-separated source bucket names to mirror (e.g. "uploads dataroom").
#                           Defaults to S3_BUCKET (the app uses one bucket for uploads and the data room).
#   LOCAL_UPLOADS_DIR       directory of uploads to copy (STORAGE_DRIVER=local), to ${BACKUP_DEST}/files
#   MIRROR_DEST_PREFIX      destination prefix for mirrors (default: ${BACKUP_DEST}/mirror)
#   S3_ENDPOINT, S3_REGION, S3_ACCESS_KEY_ID, S3_SECRET_ACCESS_KEY  source bucket settings (same as the API)
#   MIRROR_MIN_FREE_MB      disk space a copy must leave free (default 512)
# Flags:
#   --dump-only             dump and upload, but don't mirror (the pre-deploy backup)
# The mirror is copy-only: nothing here ever deletes a remote object. It lists
# both sides and copies what is missing or changed, one object at a time through
# a temporary file, so it needs disk space for the largest object, not for the
# bucket, and the two sides may use different endpoints and credentials.
set -euo pipefail

dump_only=0
for a in "$@"; do
  case "$a" in
    --dump-only) dump_only=1 ;;
    *) echo "unknown argument: $a" >&2; exit 2 ;;
  esac
done

: "${DATABASE_URL:?DATABASE_URL is required}"
command -v pg_dump >/dev/null || { echo "pg_dump not found" >&2; exit 1; }

dir="${BACKUP_DIR:-./backups}"
mkdir -p "$dir"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
file="$dir/productexit-$stamp.dump"
work=""

cleanup() {
  rm -f "$file.partial"
  if [ -n "$work" ]; then rm -rf "$work"; fi
}
trap cleanup EXIT

echo "dumping database to $file"
pg_dump -Fc --no-owner --no-privileges -f "$file.partial" "$DATABASE_URL"
mv "$file.partial" "$file"

if command -v sha256sum >/dev/null; then
  (cd "$dir" && sha256sum "$(basename "$file")" > "$(basename "$file").sha256")
else
  (cd "$dir" && shasum -a 256 "$(basename "$file")" > "$(basename "$file").sha256")
fi
echo "wrote $file and $file.sha256"

dest="${BACKUP_DEST:-}"
if [ -z "$dest" ]; then
  echo "BACKUP_DEST not set: local backup only (nothing uploaded, no bucket mirror)"
  exit 0
fi
command -v aws >/dev/null || { echo "aws CLI not found" >&2; exit 1; }
dest="${dest%/}"

# Destination-side aws wrapper.
dst_aws() {
  local args=()
  [ -n "${BACKUP_S3_ENDPOINT:-}" ] && args+=(--endpoint-url "$BACKUP_S3_ENDPOINT")
  AWS_ACCESS_KEY_ID="${BACKUP_AWS_ACCESS_KEY_ID:-${AWS_ACCESS_KEY_ID:-}}" \
  AWS_SECRET_ACCESS_KEY="${BACKUP_AWS_SECRET_ACCESS_KEY:-${AWS_SECRET_ACCESS_KEY:-}}" \
  AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-auto}" \
    aws "${args[@]+"${args[@]}"}" "$@"
}

# Source-side aws wrapper.
src_aws() {
  local args=()
  [ -n "${S3_ENDPOINT:-}" ] && args+=(--endpoint-url "$S3_ENDPOINT")
  AWS_ACCESS_KEY_ID="$S3_ACCESS_KEY_ID" \
  AWS_SECRET_ACCESS_KEY="$S3_SECRET_ACCESS_KEY" \
  AWS_DEFAULT_REGION="${S3_REGION:-us-east-1}" \
    aws "${args[@]+"${args[@]}"}" "$@"
}

# list_objects <src_aws|dst_aws> <bucket> [prefix]: "size<TAB>modified<TAB>key"
# lines (the CLI follows the pages; an empty page prints "None").
list_objects() {
  "$1" s3api list-objects-v2 --bucket "$2" ${3:+--prefix "$3"} \
    --query 'Contents[].[Size,LastModified,Key]' --output text
}

# copy_object <bucket> <size> <key> <destination>
copy_object() {
  # Keep the file name: the CLI takes the content type from its extension.
  local tmp="$work/object/${3##*/}" free
  free="$(df -Pk "$work" | awk 'NR == 2 { print $4 }')"
  if [ "$(($2 / 1024 + ${MIRROR_MIN_FREE_MB:-512} * 1024))" -ge "$free" ]; then
    echo "not enough free disk space to copy $3 ($2 bytes)" >&2
    return 1
  fi
  if ! src_aws s3 cp "s3://$1/$3" "$tmp" --only-show-errors 2>"$work/err"; then
    if grep -q '(404)' "$work/err"; then
      echo "$3 was deleted since the listing: skipped"
      return 0
    fi
    cat "$work/err" >&2
    return 1
  fi
  dst_aws s3 cp "$tmp" "$4" --only-show-errors
}

# mirror_bucket <bucket> <s3://bucket/prefix>. Called in a condition, where
# set -e is off, so every step checks for itself.
mirror_bucket() {
  local path="${2#s3://}/" dst_bucket dst_prefix size key copied=0 failed=0 in_a_row=0
  dst_bucket="${path%%/*}"
  dst_prefix="${path#*/}"
  list_objects src_aws "$1" >"$work/src" || { echo "listing s3://$1 failed" >&2; return 1; }
  list_objects dst_aws "$dst_bucket" "$dst_prefix" >"$work/dst" || { echo "listing $2 failed" >&2; return 1; }

  # Copy an object that is missing, has another size, or was modified since it
  # was copied (logos and avatars are overwritten under the same key). Times
  # are compared by the hour and a tie copies again, so an overwrite during the
  # copy isn't missed; that costs one extra copy the next night. Keys ending in
  # "/" are folder markers.
  LC_ALL=C STRIP="$dst_prefix" awk -F '\t' '
    $0 == "None" || $0 == "" { next }
    NF < 3 { print "unexpected line in the " side " listing: " $0 >"/dev/stderr"; exit 1 }
    { key = $0; sub(/^[^\t]*\t[^\t]*\t/, "", key); hour = substr($2, 1, 13) }
    side == "destination" {
      key = substr(key, length(ENVIRON["STRIP"]) + 1)
      size[key] = $1; copied[key] = hour; next
    }
    key ~ /\/$/ { next }
    !(key in size) || size[key] != $1 || hour >= copied[key] { print $1 "\t" key }
  ' side=destination "$work/dst" side=source "$work/src" >"$work/todo" || return 1

  while IFS=$'\t' read -r size key <&3; do
    mkdir -p "$work/object" || return 1
    if copy_object "$1" "$size" "$key" "$2/$key"; then
      copied=$((copied + 1)); in_a_row=0
    else
      echo "copying $key failed" >&2
      failed=$((failed + 1)); in_a_row=$((in_a_row + 1))
    fi
    rm -rf "$work/object"
    if [ "$in_a_row" -ge 10 ]; then
      echo "10 copies in a row failed: giving up on s3://$1" >&2
      break
    fi
  done 3<"$work/todo"
  echo "s3://$1: $copied of $(wc -l <"$work/todo" | tr -d ' ') new or changed objects done, $failed failed"
  [ "$failed" -eq 0 ]
}

echo "uploading dump to $dest/db/"
dst_aws s3 cp "$file" "$dest/db/$(basename "$file")"
dst_aws s3 cp "$file.sha256" "$dest/db/$(basename "$file").sha256"

if [ "$dump_only" -eq 1 ]; then
  echo "dump uploaded (--dump-only: no bucket mirror)"
  exit 0
fi

if [ -n "${LOCAL_UPLOADS_DIR:-}" ]; then
  [ -d "$LOCAL_UPLOADS_DIR" ] || { echo "LOCAL_UPLOADS_DIR $LOCAL_UPLOADS_DIR is not a directory" >&2; exit 1; }
  # Copy-only like the mirror: no --delete. The link-preview cache is redrawn
  # when it is missing.
  echo "copying uploads from $LOCAL_UPLOADS_DIR to $dest/files/ (no deletes)"
  dst_aws s3 sync "$LOCAL_UPLOADS_DIR" "$dest/files/" --exclude 'avatars/og/*' --only-show-errors
fi

buckets="${MIRROR_BUCKETS:-${S3_BUCKET:-}}"
if [ -z "$buckets" ]; then
  echo "no MIRROR_BUCKETS or S3_BUCKET set: skipping bucket mirror"
  exit 0
fi
: "${S3_ACCESS_KEY_ID:?S3_ACCESS_KEY_ID is required to mirror}"
: "${S3_SECRET_ACCESS_KEY:?S3_SECRET_ACCESS_KEY is required to mirror}"
prefix="${MIRROR_DEST_PREFIX:-$dest/mirror}"
prefix="${prefix%/}"
work="$(mktemp -d "${TMPDIR:-/tmp}/pe-backup.XXXXXX")"
mirror_failed=0
for b in $buckets; do
  echo "mirroring s3://$b to $prefix/$b/ (no deletes)"
  mirror_bucket "$b" "$prefix/$b" || mirror_failed=1
done
if [ "$mirror_failed" -ne 0 ]; then
  echo "the dump was uploaded, but the bucket mirror is incomplete" >&2
  exit 1
fi
echo "backup complete"
