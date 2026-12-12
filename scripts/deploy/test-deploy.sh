#!/usr/bin/env bash
# Tests deploy.sh with stand-ins for docker, git, curl and sudo (no Docker, no
# network). Run: scripts/deploy/test-deploy.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/bin"

stub() { { echo '#!/usr/bin/env bash'; cat; } >"$tmp/bin/$1"; chmod +x "$tmp/bin/$1"; }

# UP_FAILS and NOT_READY list the tags that fail; BROKEN is a failing command.
stub docker <<'S'
echo "docker $*" >>"$LOG"
tag="$(sed -n 's/^IMAGE_TAG=//p' .env)"
case "$*" in
  "$BROKEN"*) exit 1 ;;
  "compose up"*) echo "up $tag" >>"$LOG"; [[ " $UP_FAILS " != *" $tag "* ]] ;;
  "image ls"*) printf '%s\n' production-2222222 production-1111111 production-ccccccc '<none>' production-bbbbbbb production-aaaaaaa ;;
esac
S
stub curl <<'S'
[[ " $NOT_READY " != *" $(sed -n 's/^IMAGE_TAG=//p' .env) "* ]]
S
stub git <<'S'
echo "git ${*: -1}" >>"$LOG"
S
stub sudo <<'S'
echo "sudo $*" >>"$LOG"
[ "$BACKUP_FAILS" = 0 ]
S
stub sleep <<<'exit 0'
# deploy.sh runs on Ubuntu; BSD sed (macOS) wants an argument after -i.
if ! sed --version >/dev/null 2>&1; then
  stub sed <<'S'
if [ "$1" = -i ]; then shift; exec /usr/bin/sed -i '' "$@"; fi
exec /usr/bin/sed "$@"
S
fi

old=1111111111111111111111111111111111111111
new=2222222222222222222222222222222222222222
fails=0

# run <name> <expected exit> <expected tag afterwards> [VAR=value...]
run() {
  local name="$1" want="$2" want_tag="$3" got=0 tag
  shift 3
  root="$tmp/root" out="$tmp/out" log="$tmp/log"
  rm -rf "$root"; mkdir "$root"; : >"$log"
  printf 'COMPOSE_FILE=x\nIMAGE_TAG=production-1111111\n' >"$root/.env"
  env PATH="$tmp/bin:$PATH" LOG="$log" PE_ROOT="$root" DEPLOY_READY_ATTEMPTS=2 \
    UP_FAILS='' NOT_READY='' BROKEN=none BACKUP_FAILS=0 "$@" \
    "$here/deploy.sh" "$new" "$old" >"$out" 2>&1 || got=$?
  tag="$(sed -n 's/^IMAGE_TAG=//p' "$root/.env")"
  echo "$name"
  [ "$got" = "$want" ] || fail "exit $got, want $want"
  [ "$tag" = "$want_tag" ] || fail "IMAGE_TAG is $tag, want $want_tag"
}
fail() { echo "  FAIL: $*"; sed 's/^/    /' "$out" "$log"; fails=$((fails + 1)); }
has() { grep -qF -- "$2" "$1" || fail "no \"$2\" in $(basename "$1")"; }
hasnt() { if grep -qF -- "$2" "$1"; then fail "unexpected \"$2\" in $(basename "$1")"; fi; }

run "success" 0 production-2222222
has "$log" "cron.sh --dump-only"
hasnt "$log" "git $old"
# Running, previous and the newest three stay; only the two app repositories.
for image in productexit-server productexit-web; do
  has "$log" "docker image rm ghcr.io/productexit/$image:production-aaaaaaa"
  has "$log" "docker image rm ghcr.io/productexit/$image:production-bbbbbbb"
done
[ "$(grep -c 'image rm' "$log")" = 4 ] || fail "removed other images"
hasnt "$log" prune

run "keeps the running and previous release whatever their age" 0 production-2222222 DEPLOY_KEEP_IMAGES=0
hasnt "$log" "rm ghcr.io/productexit/productexit-server:production-2222222"
hasnt "$log" "rm ghcr.io/productexit/productexit-server:production-1111111"

for broken in "compose ps" "image ls" "image rm"; do
  run "a failing '$broken' doesn't fail a good deploy" 0 production-2222222 BROKEN="$broken"
  hasnt "$log" "git $old"
done

run "pull fails: nothing changes" 1 production-1111111 BROKEN="compose pull"
has "$log" "git $old"; hasnt "$log" "up "; hasnt "$log" sudo

run "backup fails: nothing changes" 1 production-1111111 BACKUP_FAILS=1
has "$log" "git $old"; hasnt "$log" "up "

run "up fails: rolls back" 1 production-1111111 UP_FAILS=production-2222222
has "$log" "git $old"; has "$log" "up production-1111111"; has "$out" "rolled back to production-1111111"
hasnt "$log" "image rm"

run "never ready: rolls back" 1 production-1111111 NOT_READY=production-2222222
has "$log" "git $old"; has "$log" "up production-1111111"; has "$out" "rolled back to production-1111111"

run "up fails in the rollback too" 1 production-1111111 UP_FAILS="production-2222222 production-1111111"
has "$log" "git $old"; has "$out" "the rollback failed"; hasnt "$out" "rolled back to"

run "the rollback isn't ready" 1 production-1111111 NOT_READY="production-2222222 production-1111111"
has "$out" "the site is down"

[ "$fails" = 0 ] || { echo "$fails failed"; exit 1; }
echo "deploy.sh: all passed"
