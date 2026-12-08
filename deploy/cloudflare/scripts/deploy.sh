#!/usr/bin/env bash
# Deploys one environment: checks, builds the SPA, migrates the database, then
# deploys the Worker and container. docs/DEPLOYMENT-cloudflare.md has the first-time setup.
#
#   MIGRATE_DATABASE_URL=... scripts/deploy.sh staging|production
#
# Needs Docker, Go, Node, and wrangler access (`npx wrangler login`, or
# CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID).
#
#   MIGRATE_DATABASE_URL  direct (not transaction-pooled) Postgres URL with TLS
#   CONFIRM_PRODUCTION    must be "yes" to deploy production
#   VITE_PLAUSIBLE_DOMAIN optional, built into the SPA (set it for production)
#   VITE_SENTRY_DSN       optional, built into the SPA: browser error tracking
#   VITE_SENTRY_RELEASE   optional, defaults to the commit being deployed
#   SECRETS_FILE          optional, uploaded with this version (first deploy)
set -euo pipefail

environment="${1:-}"
case "$environment" in
staging | production) ;;
*)
	echo "usage: $0 staging|production" >&2
	exit 2
	;;
esac
if [[ "$environment" == production && "${CONFIRM_PRODUCTION:-}" != yes ]]; then
	echo "set CONFIRM_PRODUCTION=yes to deploy production" >&2
	exit 2
fi

: "${MIGRATE_DATABASE_URL:?set MIGRATE_DATABASE_URL to the direct database URL of $environment}"
# The URL is never printed: it holds the password.
case "$MIGRATE_DATABASE_URL" in
*sslmode=verify-full* | *sslmode=verify-ca* | *sslmode=require*) ;;
*)
	echo "MIGRATE_DATABASE_URL must set sslmode=verify-full (or at least require)" >&2
	exit 2
	;;
esac

started_in="$PWD"
here="$(cd "$(dirname "$0")/.." && pwd)"
root="$(cd "$here/../.." && pwd)"
step() { printf '\n== %s\n' "$*"; }

step "Worker checks"
cd "$here"
npm ci --no-fund --no-audit
node scripts/check-config.mjs "$environment"
npm run typecheck
npm test

step "Build the SPA"
cd "$root/clients/web"
npm ci --no-fund --no-audit
VITE_API_URL='' \
	VITE_SENTRY_ENVIRONMENT="$environment" \
	VITE_SENTRY_RELEASE="${VITE_SENTRY_RELEASE:-$(git -C "$root" rev-parse --short HEAD 2>/dev/null || true)}" \
	npm run build

step "Check that the Worker and container build"
cd "$here"
npx wrangler deploy --env "$environment" --dry-run

# Before the new code, so a failed migration leaves the old version serving.
# The old version keeps running against the new schema until the deploy ends.
step "Migrate the $environment database"
cd "$root/server"
DATABASE_URL="$MIGRATE_DATABASE_URL" go run ./cmd/migrate

step "Deploy $environment"
cd "$here"
args=(deploy --env "$environment")
if [[ -n "${SECRETS_FILE:-}" ]]; then
	# Relative to where the script was called from.
	[[ "$SECRETS_FILE" = /* ]] || SECRETS_FILE="$started_in/$SECRETS_FILE"
	args+=(--secrets-file "$SECRETS_FILE")
fi
npx wrangler "${args[@]}"

step "Smoke test"
"$here/scripts/smoke.sh" "$environment"
