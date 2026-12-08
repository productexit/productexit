#!/usr/bin/env bash
# Entry point for automatic deploys (docs/DEPLOYMENT.md, "Automatic deploys").
# The CI deploy key is pinned to this script in ~/.ssh/authorized_keys with
# command="...", so a leaked key can only ask for a commit that is already on
# origin/main to be deployed, never run a shell. The command it accepts:
#
#   deploy <full commit sha> [--rollback]
#
# from SSH_ORIGINAL_COMMAND, or as arguments when run by hand on the droplet.
# Without --rollback, a commit older than the one checked out is skipped, so a
# slow run can't undo a newer deploy. It checks the commit out and hands over
# to that commit's deploy.sh, so a change to the deploy steps applies to the
# deploy that ships it.
set -euo pipefail

die() {
  echo "deploy: $*" >&2
  exit 1
}

main() {
  local -a args
  read -r -a args <<<"${SSH_ORIGINAL_COMMAND:-$*}"
  [ "${args[0]:-}" = deploy ] || die "usage: deploy <sha> [--rollback]"
  local sha="${args[1]:-}" mode="${args[2]:-}"
  [ "${#args[@]}" -le 3 ] || die "usage: deploy <sha> [--rollback]"
  [[ $sha =~ ^[0-9a-f]{40}$ ]] || die "the commit must be a full 40-character sha"
  case "$mode" in "" | --rollback) ;; *) die "unknown option" ;; esac

  local root="${PE_ROOT:-/srv/productexit}"
  cd "$root"

  # One deploy at a time; the lock is held until deploy.sh exits.
  exec 9>"${XDG_RUNTIME_DIR:-/tmp}/productexit-deploy.lock"
  flock -n 9 || die "another deploy is running"

  git fetch --quiet origin main
  git cat-file -e "$sha^{commit}" 2>/dev/null || die "unknown commit $sha"
  git merge-base --is-ancestor "$sha" origin/main || die "$sha is not on main"

  local prev
  prev="$(git rev-parse HEAD)"
  if [ -z "$mode" ] && [ "$sha" != "$prev" ] && git merge-base --is-ancestor "$sha" "$prev"; then
    echo "deploy: $sha is older than the deployed ${prev::7}; skipping (use --rollback to go back)"
    exit 0
  fi

  git -c advice.detachedHead=false checkout --quiet --detach "$sha"
  exec "$root/scripts/deploy/deploy.sh" "$sha" "$prev"
}

# Inside a function so bash has read the whole script before git checkout
# replaces this file.
main "$@"
exit
