#!/usr/bin/env bash
# Deploys one commit's images on the droplet (docs/DEPLOYMENT.md). Started by
# ssh-entry.sh after it has checked out <sha>; <prev> is the commit that was
# checked out before, which is where a failed deploy goes back to.
#
#   deploy.sh <sha> <prev>
#
# Steps: pull the new images (the old containers keep serving), take the
# pre-deploy dump, point IMAGE_TAG at the new build, restart, and wait for
# /health/ready. If the new release doesn't become ready, it puts the previous
# IMAGE_TAG and commit back, restarts on them and exits non-zero. Migrations
# that already ran stay applied, which is why they must work with the previous
# release.
set -euo pipefail

log() { echo "deploy: $*"; }

env_value() {
  # .env is valid bash (scripts/backup/cron.sh sources it too).
  (
    set -a
    # shellcheck disable=SC1091
    . ./.env
    printf '%s' "${!1:-}"
  )
}

set_tag() {
  if grep -q '^IMAGE_TAG=' .env; then
    sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=$1/" .env
  else
    printf 'IMAGE_TAG=%s\n' "$1" >>.env
  fi
}

ready_url="${DEPLOY_READY_URL:-http://127.0.0.1:3000/health/ready}"

wait_ready() {
  local i
  # Migrations run at API startup, so allow a few minutes.
  for i in $(seq 1 "${DEPLOY_READY_ATTEMPTS:-60}"); do
    if curl -fsS -m 5 -o /dev/null "$ready_url"; then
      return 0
    fi
    [ "$i" = 1 ] && log "waiting for $ready_url"
    sleep 5
  done
  return 1
}

main() {
  local sha="$1" prev="$2"
  local root="${PE_ROOT:-/srv/productexit}"
  cd "$root"

  local tag="production-${sha::7}" prev_tag
  prev_tag="$(env_value IMAGE_TAG)"

  if [ "$tag" = "$prev_tag" ] && [ "$sha" = "$prev" ] && curl -fsS -m 5 -o /dev/null "$ready_url"; then
    log "$tag is already deployed and ready"
    return 0
  fi
  log "deploying $tag (was ${prev_tag:-none})"

  # Pull first: a missing image stops the deploy before anything changes.
  if ! IMAGE_TAG="$tag" docker compose pull --quiet; then
    git -c advice.detachedHead=false checkout --quiet --detach "$prev"
    log "pulling $tag failed; nothing was changed"
    return 1
  fi

  log "taking the pre-deploy dump"
  if ! sudo -n "$root/scripts/backup/cron.sh"; then
    git -c advice.detachedHead=false checkout --quiet --detach "$prev"
    log "the backup failed; nothing was changed"
    return 1
  fi

  set_tag "$tag"
  docker compose up -d --remove-orphans

  if wait_ready; then
    docker compose ps
    docker image prune -f >/dev/null
    log "$tag is live"
    return 0
  fi

  log "$tag did not become ready; rolling back to ${prev_tag:-the previous release}"
  docker compose ps
  if [ -z "$prev_tag" ]; then
    log "no previous IMAGE_TAG to go back to; fix it by hand (docker compose logs server)"
    return 1
  fi
  set_tag "$prev_tag"
  git -c advice.detachedHead=false checkout --quiet --detach "$prev"
  docker compose up -d --remove-orphans
  if wait_ready; then
    log "rolled back to $prev_tag; read docker compose logs server on the droplet for why"
  else
    log "the rollback is not ready either; the site is down (docker compose logs server)"
  fi
  return 1
}

main "$@"
exit
