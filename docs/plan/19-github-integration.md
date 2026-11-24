# 19 · GitHub integration

**Priority:** P1 · **Size:** M · **Depends on:** —

## Goal

Sellers prove the code exists and is actively maintained without exposing it. During handover, moving the repository to the buyer is checked by the platform instead of each side taking the other's word.

## Current state

- GitHub is shown as "Soon". `handover_items.kind` includes `github_repo`, which today is confirmed by hand by the buyer.

## Stories

### 19.1 Connect a GitHub App

*As a seller, I want to connect my repositories read-only, so that buyers see verified code activity.*

**Acceptance criteria**
- Register a **GitHub App** (not OAuth app). Permissions: `metadata:read`, `contents:read` (only for stats, never served), and `administration:read`. The app id, private key and webhook secret go through `integrations.Defs`.
- The seller installs the app on the selected repos and picks which repos belong to the product (`product_repos (product_id, installation_id, repo_id, full_name)`).
- One repo can be linked to only one active product.

### 19.2 Code stats on the listing

*As a buyer, I want evidence of the codebase's size, activity and stack.*

**Acceptance criteria**
- A daily sync computes, per repo:
  - language breakdown (GitHub languages API)
  - commits in the last 30 and 90 days, and the last commit date
  - contributor count
  - repo age
  - open issues
  - lines of code, approximately (from the languages bytes)
  - whether CI is configured (workflows exist)
- The listing page shows a "Code" card with a "Verified via GitHub" badge. Repo names are **not** shown unless the seller chooses to, and never when the NDA hides identity or tech.
- The tech stack field can be suggested from the languages. The seller confirms it.

### 19.3 Verified repo transfer

*As a buyer, I want the platform to confirm the repo is really mine.*

**Acceptance criteria**
- For a `github_repo` handover item, the buyer links their GitHub username (OAuth "Sign in with GitHub" to prove it).
- "Check transfer" calls the GitHub API to confirm the repo is now owned by the buyer, or that the buyer has admin rights on it. On success, the item is auto-confirmed with a `deal_events` entry `repo_transfer_verified`.
- The seller's app installation is removed when ownership moves. Handle the `installation_repositories` webhook.

## Out of scope

- Static code analysis or security scanning (possible paid add-on, epic 23).
- GitLab and Bitbucket.
