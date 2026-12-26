#!/usr/bin/env bash
# Prints "true" when a commit on main holds exactly the files that passed CI on
# its pull request, so Build images needn't test them again; otherwise "false",
# and CI runs in full before anything is deployed.
#
#   GH_TOKEN=... GITHUB_REPOSITORY=owner/name scripts/ci/tested-in-pr.sh <sha>
#
# main only takes pull requests that are up to date with it, and merging one of
# those leaves main with the same tree as the pull request's last commit. The
# trees differ when an admin bypassed that rule, and a direct push has no pull
# request. Anything unclear, an API error included, is "false".
set -euo pipefail

sha="${1:?commit sha}"
repo="${GITHUB_REPOSITORY:?must be set}"
# GitHub can take a few seconds to link a new commit to its pull request.
tries="${TESTED_TRIES:-5}"
wait_seconds="${TESTED_WAIT:-3}"

no() {
  echo "Not tested in a pull request: $*" >&2
  echo false
  exit 0
}

tree_of() { gh api "repos/$repo/commits/$1" --jq .commit.tree.sha; }

head=""
for ((i = 1; i <= tries; i++)); do
  head="$(gh api "repos/$repo/commits/$sha/pulls" \
    --jq "[.[] | select(.merge_commit_sha == \"$sha\" and .merged_at != null and .base.ref == \"main\")][0].head.sha // \"\"")" || head=""
  [ -z "$head" ] || break
  ((i == tries)) || sleep "$wait_seconds"
done
[ -n "$head" ] || no "$sha is not the merge of a pull request"

merged_tree="$(tree_of "$sha")" || no "can't read $sha"
head_tree="$(tree_of "$head")" || no "can't read $head"
[ -n "$merged_tree" ] && [ "$merged_tree" = "$head_tree" ] ||
  no "$sha differs from the pull request's last commit $head"

passed="$(gh api "repos/$repo/actions/workflows/ci.yml/runs?head_sha=$head&event=pull_request" \
  --jq '[.workflow_runs[] | select(.conclusion == "success")] | length')" || no "can't read the CI runs of $head"
[[ $passed =~ ^[1-9][0-9]*$ ]] || no "CI has no passing run for $head"

echo "CI passed on $head, which has the same files" >&2
echo true
