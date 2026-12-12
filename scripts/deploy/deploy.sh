#!/usr/bin/env bash
# Deploys one commit's images on the droplet (docs/DEPLOYMENT.md). Started by
# ssh-entry.sh after it has checked out <sha>; <prev> is the commit that was
# checked out before, which is where a failed deploy goes back to.
#
#   deploy.sh <sha> <prev>
#
# Steps: pull the new images (the old containers keep serving), take the
# pre-deploy dump, point IMAGE_TAG at the new build, restart, and wait for
# /health/ready. If any step from IMAGE_TAG on fails, or the new release doesn't
# become ready, it puts the previous IMAGE_TAG and commit back, restarts on them
# and exits non-zero. Migrations that already ran stay applied, which is why
# they must work with the previous release. After a good deploy it removes this
# app's old images (DEPLOY_KEEP_IMAGES, default 3, newest ones stay).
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

# Every step is tried even if an earlier one failed: part of a rollback is
# better than none.
roll_back() {
  local prev_tag="$1" prev="$2" ok=1
  docker compose ps || true
  if [ -z "$prev_tag" ]; then
    log "no previous IMAGE_TAG to go back to; fix it by hand (docker compose logs server)"
    return
  fi
  log "rolling back to $prev_tag"
  set_tag "$prev_tag" || { ok=0; log "could not put IMAGE_TAG=$prev_tag back in .env"; }
  git -c advice.detachedHead=false checkout --quiet --detach "$prev" ||
    { ok=0; log "could not check out $prev"; }
  if ! docker compose up -d --remove-orphans; then
    log "the rollback failed: docker compose up failed; the site may be down (docker compose ps, docker compose logs server)"
  elif ! wait_ready; then
    log "the rollback is not ready either; the site is down (docker compose logs server)"
  elif [ "$ok" = 0 ]; then
    log "the site answers, but the rollback is incomplete (see above); check IMAGE_TAG in .env and git status"
  else
    log "rolled back to $prev_tag; read docker compose logs server on the droplet for why"
  fi
}

# Every deploy pulls uniquely tagged images, which docker image prune never
# removes. Removes old tags of this app's two repositories only, keeping the
# running release, the previous one and the newest few. Without -f, docker also
# refuses to remove an image a container uses.
prune_images() {
  local tag="$1" prev_tag="$2" keep="${DEPLOY_KEEP_IMAGES:-3}" repo name tags t n
  repo="$(env_value IMAGE_REPO)" || return 1
  for name in productexit-server productexit-web; do
    # Newest first.
    tags="$(docker image ls --format '{{.Tag}}' "${repo:-ghcr.io/productexit}/$name")" || return 1
    n=0
    for t in $tags; do
      n=$((n + 1))
      case "$t" in "$tag" | "$prev_tag" | "<none>") continue ;; esac
      [ "$n" -gt "$keep" ] || continue
      docker image rm "${repo:-ghcr.io/productexit}/$name:$t" >/dev/null || log "could not remove the old image $name:$t"
    done
  done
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

  # The dump is what protects a deploy. The bucket mirror is left to the
  # nightly backup, so its size or a failure in it can't hold up a deploy.
  log "taking the pre-deploy dump"
  if ! sudo -n "$root/scripts/backup/cron.sh" --dump-only; then
    git -c advice.detachedHead=false checkout --quiet --detach "$prev"
    log "the backup failed; nothing was changed"
    return 1
  fi

  # From here on a failure must reach roll_back, so no bare commands (set -e
  # would exit with the new tag still in .env).
  if ! set_tag "$tag"; then
    log "writing IMAGE_TAG failed"
  elif ! docker compose up -d --remove-orphans; then
    log "docker compose up failed for $tag"
  elif ! wait_ready; then
    log "$tag did not become ready"
  else
    log "$tag is live"
    docker compose ps || true
    prune_images "$tag" "$prev_tag" || log "could not list old images to remove; the deploy is fine"
    return 0
  fi
  roll_back "$prev_tag" "$prev"
  return 1
}

main "$@"
exit
