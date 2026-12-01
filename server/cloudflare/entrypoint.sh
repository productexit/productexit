#!/bin/sh
# Entrypoint of the Cloudflare container image (../Dockerfile.cloudflare).
#
# Checks that the database URL asks for TLS, writes an optional CA file, then
# runs the API as an unprivileged user. Avatars, logos, gallery images, the
# Open Graph cache, data-room files and exports go to R2 through the S3 API
# (STORAGE_DRIVER=s3). This image does not mount a bucket.
set -eu

APP_UID=65532

log() { printf '{"time":"%s","level":"%s","msg":"%s"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "$2"; }
die() { log ERROR "$1"; exit 1; }
require() {
	eval "value=\${$1:-}"
	[ -n "$value" ] || die "$1 is required"
}

require DATABASE_URL

# The database is reached over the public internet, so TLS is not optional. The
# URL is never printed: it holds the password.
if [ "${ALLOW_INSECURE_DATABASE:-}" != "true" ]; then
	case "$DATABASE_URL" in
	*sslmode=verify-full* | *sslmode=verify-ca* | *sslmode=require*) ;;
	*) die "DATABASE_URL must set sslmode=verify-full (or at least require)" ;;
	esac
fi

# For a provider with its own certificate authority. pgx reads PGSSLROOTCERT.
if [ -n "${DATABASE_CA_PEM:-}" ]; then
	mkdir -p /run/productexit
	printf '%s\n' "$DATABASE_CA_PEM" >/run/productexit/db-ca.pem
	chmod 644 /run/productexit/db-ca.pem
	export PGSSLROOTCERT=/run/productexit/db-ca.pem
	unset DATABASE_CA_PEM
fi

# exec so a SIGTERM (a deploy or a host restart) reaches the API directly.
export HOME=/tmp
exec su-exec "$APP_UID:$APP_UID" "${SERVER_BIN:-/server}"
