#!/usr/bin/env bash
# Runs one share of a Go package's tests with the race detector. CI splits
# internal/service this way: its tests share a database, so they run one after
# another, and each CI job brings a Postgres of its own.
#
#   TEST_DATABASE_URL=... scripts/ci/test-shard.sh <shard, from 1> <shards> [package]
#
# Every test is dealt out by its place in the binary's own list, so a new test
# joins a shard by itself. The script fails unless the shards together hold each
# test exactly once, and unless every test in this shard reported a result.
set -euo pipefail

shard="${1:?shard number, from 1}"
shards="${2:?number of shards}"
package="${3:-internal/service}"
if ! [[ $shard =~ ^[1-9][0-9]*$ && $shards =~ ^[1-9][0-9]*$ ]] || ((shard > shards)); then
  echo "shard must be between 1 and the number of shards (got $shard of $shards)" >&2
  exit 2
fi
# Without a database the integration tests skip, which would look like a pass.
: "${TEST_DATABASE_URL:?must be set}"

cd "$(dirname "$0")/../../server"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

go test -race -c -o "$tmp/tests" "./$package"
cd "$package" # where go test runs a package's tests

"$tmp/tests" -test.list '^(Test|Example|Fuzz)' > "$tmp/all"
[ -s "$tmp/all" ] || { echo "no tests found in $package" >&2; exit 1; }

deal() { awk -v n="$1" -v of="$shards" '(NR - 1) % of == n - 1' "$tmp/all"; }

for ((i = 1; i <= shards; i++)); do deal "$i"; done | sort > "$tmp/dealt"
if ! sort "$tmp/all" | diff - "$tmp/dealt"; then
  echo "the shards don't hold every test exactly once" >&2
  exit 1
fi

deal "$shard" > "$tmp/mine"
want="$(wc -l < "$tmp/mine" | tr -d ' ')"
((want > 0)) || { echo "shard $shard has no tests" >&2; exit 1; }
echo "Shard $shard of $shards: $want of $(wc -l < "$tmp/all" | tr -d ' ') tests in $package"

status=0
"$tmp/tests" -test.v -test.timeout 10m -test.run "^($(paste -sd'|' "$tmp/mine"))\$" > "$tmp/log" 2>&1 || status=$?
if ((status != 0)); then
  cat "$tmp/log"
  echo "Failed:"
  grep -E '^ *--- FAIL' "$tmp/log" || echo "(no single test: see the log above)"
  exit "$status"
fi

# A result can follow a test's own output on the same line, so don't anchor it.
got="$(grep -oE -- '--- (PASS|SKIP): [^ /]+ \(' "$tmp/log" | awk '{print $3}' | sort -u | grep -cxFf "$tmp/mine" || true)"
if [ "$got" != "$want" ]; then
  echo "expected results from $want tests, got $got" >&2
  exit 1
fi
grep -E '^--- SKIP' "$tmp/log" || true
echo "ok: $got tests"
