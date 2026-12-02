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
#   MIRROR_DEST_PREFIX      destination prefix for mirrors (default: ${BACKUP_DEST}/mirror)
#   S3_ENDPOINT, S3_REGION, S3_ACCESS_KEY_ID, S3_SECRET_ACCESS_KEY  source bucket settings (same as the API)
# Mirror is copy-only: `aws s3 sync` is run WITHOUT --delete, so remote objects are never removed.
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is required}"
command -v pg_dump >/dev/null || { echo "pg_dump not found" >&2; exit 1; }

dir="${BACKUP_DIR:-./backups}"
mkdir -p "$dir"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
file="$dir/productexit-$stamp.dump"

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

echo "uploading dump to $dest/db/"
dst_aws s3 cp "$file" "$dest/db/$(basename "$file")"
dst_aws s3 cp "$file.sha256" "$dest/db/$(basename "$file").sha256"

buckets="${MIRROR_BUCKETS:-${S3_BUCKET:-}}"
if [ -z "$buckets" ]; then
  echo "no MIRROR_BUCKETS or S3_BUCKET set: skipping bucket mirror"
  exit 0
fi
prefix="${MIRROR_DEST_PREFIX:-$dest/mirror}"
prefix="${prefix%/}"
for b in $buckets; do
  echo "mirroring s3://$b to $prefix/$b/ (no deletes)"
  # Stage through a local directory so source and destination may use different endpoints/credentials.
  stage="$(mktemp -d)"
  src_args=()
  [ -n "${S3_ENDPOINT:-}" ] && src_args+=(--endpoint-url "$S3_ENDPOINT")
  AWS_ACCESS_KEY_ID="${S3_ACCESS_KEY_ID:?S3_ACCESS_KEY_ID is required to mirror}" \
  AWS_SECRET_ACCESS_KEY="${S3_SECRET_ACCESS_KEY:?S3_SECRET_ACCESS_KEY is required to mirror}" \
  AWS_DEFAULT_REGION="${S3_REGION:-us-east-1}" \
    aws "${src_args[@]+"${src_args[@]}"}" s3 sync "s3://$b" "$stage" --only-show-errors
  dst_aws s3 sync "$stage" "$prefix/$b/" --only-show-errors
  rm -rf "$stage"
done
echo "backup complete"
