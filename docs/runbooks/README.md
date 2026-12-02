# Runbooks

Operations procedures for Product Exit. Each one is checked against the code it describes; update it when that code changes.

| Runbook | What it covers |
|---|---|
| [backup-restore.md](backup-restore.md) | Backing up and restoring the database and uploaded files. |
| [dispute-refer-to-escrow.md](dispute-refer-to-escrow.md) | Resolving a dispute with "refer to Escrow.com". |
| [escrow-sync-stuck.md](escrow-sync-stuck.md) | Diagnosing and clearing a stuck Escrow.com sync. |
| [outbox-backlog.md](outbox-backlog.md) | Handling a backlog or failures in the email outbox, including requeueing failed rows from the admin portal. |
| [suspend-fraudulent-seller.md](suspend-fraudulent-seller.md) | Suspending a seller (and what it does to their listings, offers, bids and deals), removing a listing, escrow and dispute position, buyer communication, reinstatement and audit trail. |
| [webhook-secret-rotation.md](webhook-secret-rotation.md) | Rotating the Stripe, Stripe Connect, Resend, Escrow.com (with a current and previous token overlap), Checkr and GitHub webhook secrets without losing events. |
