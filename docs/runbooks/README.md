# Runbooks

Operations procedures for Product Exit. Each one is checked against the code it describes; update it when that code changes.

| Runbook | What it covers |
|---|---|
| [backup-restore.md](backup-restore.md) | Backing up and restoring the database and uploaded files. |
| [boosts.md](boosts.md) | Running a paid listing boost (epic 32): reviewing the ad, building the campaign by hand in Ads Manager or setting up and following the Meta Marketing API mode, pausing and ending, Meta rejections, retries and refunds. |
| [dispute-refer-to-escrow.md](dispute-refer-to-escrow.md) | Resolving a dispute with "refer to Escrow.com". |
| [escrow-sync-stuck.md](escrow-sync-stuck.md) | Diagnosing and clearing a stuck Escrow.com sync. |
| [legal-publish.md](legal-publish.md) | Publishing a Terms, Privacy, Acceptable Use, Cookie or Fees version from `/admin/legal`: re-acceptance, choosing the effective date, the notice email, checks after it takes effect, and correcting a mistake. |
| [managed-postgres.md](managed-postgres.md) | Moving production from the Postgres container to the DigitalOcean managed cluster: rehearsal, switch, checks and going back. |
| [outbox-backlog.md](outbox-backlog.md) | Handling a backlog or failures in the email outbox, including requeueing failed rows from the admin portal. |
| [support.md](support.md) | Setting up `support@productexit.com` (helpdesk, SPF/DKIM/DMARC, auto-acknowledgement), the rota, proposed response targets, escalation, canned replies, and what support must never do. |
| [suspend-fraudulent-seller.md](suspend-fraudulent-seller.md) | Suspending a seller (and what it does to their listings, offers, bids and deals), removing a listing, escrow and dispute position, buyer communication, reinstatement and audit trail. |
| [webhook-secret-rotation.md](webhook-secret-rotation.md) | Rotating the Stripe, Stripe Connect, Resend, Escrow.com (with a current and previous token overlap), Checkr and GitHub webhook secrets without losing events. |
