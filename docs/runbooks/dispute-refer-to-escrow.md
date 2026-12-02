# Runbook: resolving a dispute with "refer to Escrow.com"

## When to use

A deal is `disputed`, money is (or may be) held by Escrow.com, and staff want
Escrow.com's own dispute process to decide it. Only admins resolve disputes;
support can read and add notes.

## What the outcome does

- It records the resolution (`outcome = refer_to_escrow`, resolver, note), emails
  both parties (`deal_dispute_resolved`) with the note, and writes the audit trail.
- It requires a funded deal: `funded_at` set **or** a live Escrow.com transaction.
  Otherwise the API returns 409 "Nothing is held in escrow for this deal. Resume
  or cancel it instead."
- It **leaves the deal `disputed`**. It never moves money, never completes, refunds
  or cancels the deal, and does not change the listing.
- The deal then ends only when the escrow syncer (or a refresh or webhook-triggered
  sync) sees Escrow.com disburse: to the seller -> `completed` and listing `sold`;
  to the buyer -> `refunded`. See `escrow-sync-stuck.md`.
- By contrast, `resume` returns the deal to its pre-dispute status and `cancel` is
  refused (409) once funded.

## Symptoms

- An open dispute in `/admin/disputes` where the deal is funded, the parties
  cannot agree, and the handover or acceptance is blocked.

## Steps

1. Sign in as an admin (two-factor must be on, otherwise `403 MFA_REQUIRED`). Open
   `/admin/disputes`, then the dispute at `/admin/disputes/{disputeId}`. Opening it
   shows the whole deal room as staff and writes `deal.staff_viewed` to `audit_log`.
2. Confirm the deal is funded: the screen preselects "refer to Escrow.com" and
   disables "cancel" only when funded, and disables "refer" when not.
3. Check the Escrow.com transaction (sandbox or live dashboard, matching
   `APP_ENV`) so you can tell the parties its state, and confirm the parties and
   amount match the deal.
4. Add a `parties`-visible note if useful (`POST /admin/disputes/{id}/notes`): it
   appears to both as "Product Exit support" and is emailed. `internal` notes stay
   private.
5. Choose "Refer to Escrow.com", write a note (required, 1 to 4000 characters, shown to
   both parties and emailed), and submit. The API call is
   `POST /api/v1/admin/disputes/{disputeId}/resolve` with
   `{"outcome": "refer_to_escrow", "note": "..."}`; it returns 204. A repeat returns
   409 "already resolved"; a deal no longer disputed returns 409.
6. Tell both parties, in the note and in any support reply (suggested wording): "The
   payment is held by Escrow.com, so Escrow.com's dispute process decides the
   money, not Product Exit. Please raise or continue the dispute with Escrow.com
   using your transaction. The deal stays paused here until Escrow.com releases the
   money to the seller or refunds the buyer, and then it updates by itself."
   Do not promise an outcome or timing, and never share one party's email with the
   other.

## Verification

- The dispute shows resolved with outcome `refer to escrow` and your note; the deal
  is still `disputed`.
- `audit_log` has `deal.dispute_resolved` (details: dispute id, outcome) by your
  user, and the deal timeline has a `dispute_resolved` event.
- Both parties have the `deal_dispute_resolved` outbox email (see
  `outbox-backlog.md` if not).
- Later, once Escrow.com disburses: the deal becomes `completed` or `refunded`, with
  `deal.escrow_released` or `deal.escrow_refunded` in `audit_log`.

## Escalation

Escalate to engineering if the deal stays `disputed` after Escrow.com has
disbursed and a refresh and the syncer did not move it (`escrow-sync-stuck.md`),
or if the Escrow.com parties or amount do not match. Escalate to Escrow.com support
for the dispute itself. Legal or fraud concerns go to the account owner for the
platform; suspending a party uses the admin suspend action, not this outcome.

## Related code

- `server/internal/service/deals.go` (`ResolveDispute`, `disputeOutcomeText`)
- `server/internal/service/admin_disputes.go` (admin check, `DisputeDetail`)
- `server/internal/httpserver/admin_disputes.go` (`adminResolveDispute`), routes in `server/internal/httpserver/server.go`
- `server/internal/service/escrow.go` (`markReleased`, `markRefunded`)
- `clients/web/src/pages/admin/dispute-page.tsx`, `disputes-page.tsx`
