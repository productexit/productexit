#!/usr/bin/env bash
# Checks a deployed environment from outside.
#
#   scripts/smoke.sh staging|production|https://host
#
# For a staging site behind Cloudflare Access, set CF_ACCESS_CLIENT_ID and
# CF_ACCESS_CLIENT_SECRET to a service token.
set -euo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
case "${1:-}" in
http://* | https://*) origin="$1" ;;
staging | production)
	origin="$(cd "$here" && node --input-type=module -e '
		import { unstable_readConfig as read } from "wrangler"
		console.log(read({ config: "wrangler.jsonc", env: process.argv[1] }).vars.PUBLIC_WEB_ORIGIN)
	' "$1")"
	;;
*)
	echo "usage: $0 staging|production|https://host" >&2
	exit 2
	;;
esac

curl_args=(--silent --show-error --max-time 100)
if [[ -n "${CF_ACCESS_CLIENT_ID:-}" ]]; then
	curl_args+=(-H "CF-Access-Client-Id: $CF_ACCESS_CLIENT_ID" -H "CF-Access-Client-Secret: ${CF_ACCESS_CLIENT_SECRET:?}")
fi

# The first request after a deploy replaces the container, so allow a while.
echo "waiting for $origin"
ready=0
for _ in $(seq 1 60); do
	if curl "${curl_args[@]}" --fail "$origin/_edge/ready" >/dev/null 2>&1; then
		ready=1
		break
	fi
	sleep 5
done
[[ "$ready" == 1 ]] || {
	echo "FAIL: $origin/_edge/ready never succeeded. See: npx wrangler tail --env <environment>, and the container logs in the dashboard." >&2
	exit 1
}

failed=0
check() { # path expected-status [text the headers or body must contain]
	local out status
	out="$(curl "${curl_args[@]}" --include "$origin$1")" || out=""
	status="$(printf '%s' "$out" | awk 'NR==1 {print $2}')"
	if [[ "$status" != "$2" ]] || { [[ -n "${3:-}" ]] && ! grep -qi -- "$3" <<<"$out"; }; then
		echo "FAIL $1: status ${status:-none}, wanted $2 ${3:-}" >&2
		failed=1
	else
		echo "ok   $1"
	fi
}
check /_edge/ready 200
check /api/v1/settings 200
# The renderer filled in the meta tags: the API read the shell and answered.
check / 200 'property="og:title"'
check / 200 'content-security-policy-report-only'
check /login 200 'x-frame-options: DENY'
check /reset-password 200 'referrer-policy: no-referrer'
check /robots.txt 200
check /sitemap.xml 200
check /assets/missing.js 404
check /public-api/v1/listings 401
# Metrics need a token: 401 with METRICS_TOKEN set, 404 without.
metrics_status="$(curl "${curl_args[@]}" --output /dev/null --write-out '%{http_code}' "$origin/_edge/metrics")" || metrics_status=""
if [[ "$metrics_status" == 401 || "$metrics_status" == 404 ]]; then
	echo "ok   /_edge/metrics is closed without a token"
else
	echo "FAIL /_edge/metrics: status ${metrics_status:-none}, wanted 401 or 404" >&2
	failed=1
fi
exit "$failed"
