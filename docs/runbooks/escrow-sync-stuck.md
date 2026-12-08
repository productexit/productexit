# Runbook: Escrow.com sync stuck

## When to use

A deal is still `awaiting_funding` or `handover_in_progress`, but Escrow.com
shows the transaction has moved on (funded, released, refunded or cancelled).
Product Exit only **mirrors** Escrow.com into `escrow_transactions`. Parties pay,
ship, accept and dispute on Escrow.com, so the fix is always to get the mirror
to re-read Escrow.com. Never edit `deals` or `escrow_transactions` by hand.

## How the mirror works

- `EscrowService.RunSyncer` runs every 5 minutes in every API instance. Each tick
  syncs up to 50 transactions in `pending` or `funded` status whose `synced_at`
  is null or older than half the interval (2.5 min), oldest first.
- Each sync fetches the transaction from Escrow.com, then locks the deal and the
  escrow row and applies the state. Transitions are idempotent.
- `POST /api/v1/webhooks/escrowcom/{token}` is unsigned. The path token must match
  `ESCROW_WEBHOOK_TOKEN` (or `ESCROW_WEBHOOK_TOKEN_PREVIOUS` during a rotation). The body is only used to pick which transaction to
  re-fetch (if it cannot be read, all open ones are synced in the background).
  A webhook never moves a deal by itself.
- `POST /api/v1/deals/{id}/escrow/refresh` (buyer or seller of the deal, signed in)
  re-reads the open transaction. If Escrow.com is unreachable it is not an error
  and the stored state is returned.
- Mapping: secured -> deal `handover_in_progress` and `funded_at`; disbursed to
  seller -> `completed` and listing `sold`; disbursed to buyer -> `refunded`;
  cancelled before payment -> buyer can start a new attempt.
- Funding and release only count while the Escrow.com parties and amount still
  match the deal. A mismatch is logged and counted, and the deal is not moved.
- Only rows with status `pending` or `funded` are synced. `released`, `refunded`
  and `cancelled` are terminal.

## Symptoms

- A party says they paid or accepted, but the deal room has not changed.
- Alert `EscrowSyncErrors` (`productexit_escrow_sync_failures_total` increased in
  15 minutes), `WebhookServerErrors` or `WebhookClientErrors` on
  `/api/v1/webhooks/escrowcom/{token}`, or `BackgroundLoopStalled` /
  `BackgroundLoopFailing` for loop `escrow_syncer`.
- API logs: `escrow sync`, `escrow.com transaction no longer matches the deal; not
  moving it`.

## Steps

1. Find the deal (admin deal/dispute screens, or the deal reference) and note its
   status. Open the Escrow.com transaction (step 2) and compare.
2. Check Escrow.com. The transaction id is `escrow_transactions.provider_ref`;
   the Escrow.com reference is the deal reference (`-2`, `-3` after a cancelled
   attempt). With no `ESCROW_API_BASE` set, the API uses the **sandbox** unless
   `APP_ENV=production`, so look on the matching site: the Escrow.com sandbox
   dashboard for dev (and for the droplet before the go-live reset, when `ESCROW_API_BASE` is set to the sandbox), the live dashboard for production. Confirm the
   buyer and seller emails and the amount match the deal; if they do not, go to
   Escalation (the sync refuses to move it on purpose).
3. **Production access:** check the stored row (do not paste emails or tokens into
   shared notes):
   `SELECT status, amount_cents, currency, buyer_agreed, seller_agreed, synced_at, updated_at FROM escrow_transactions WHERE deal_id = '<deal id>' ORDER BY created_at DESC;`
   - `synced_at` recent and status `pending`/`funded`: the syncer is running and
     Escrow.com is not reporting a change yet, or a mismatch is blocking it.
   - `synced_at` old or null: the syncer is not reaching this row (step 5).
   - Status already terminal but the deal is not: escalate, do not patch.
4. Ask a party to open the deal room and trigger `POST /deals/{id}/escrow/refresh`
   (the deal room calls it when they return from Escrow.com), or call it with
   their session in a local environment. Re-check the deal.
5. Check the loop and credentials. In **production** (needs metrics token and log
   access): `productexit_loop_last_success_timestamp_seconds{loop="escrow_syncer"}`
   and `productexit_escrow_sync_failures_total`; API logs for `escrow sync`
   errors. Check `/admin/integrations` for `ESCROW_API_EMAIL`, `ESCROW_API_KEY`,
   `ESCROW_API_BASE` (a stored value overrides the env var). With no key the
   syncer does nothing, silently.
6. If the webhook is being refused (4xx), compare the URL token registered with
   Escrow.com to `ESCROW_WEBHOOK_TOKEN` (and `ESCROW_WEBHOOK_TOKEN_PREVIOUS`, if a
   rotation is in progress). Keep any access log off that path (nginx skips
   it; Caddy's access log stays off), since it would record the token. The syncer catches up within 5 minutes
   regardless.
7. Wait up to two sync ticks (about 10 minutes) after fixing credentials or
   connectivity. No manual replay is needed.

## Verification

- `escrow_transactions.status` and `synced_at` have advanced, and the deal shows
  the expected status (`handover_in_progress` with `funded_at`, `completed`,
  `refunded`, or a fresh `awaiting_funding` after a cancel).
- The deal timeline has the event (funded, escrow released, refunded or cancelled)
  and `audit_log` has `deal.escrow_funded`, `deal.escrow_released`,
  `deal.escrow_refunded` or `deal.escrow_cancelled`.
- Both parties received the matching email (`deal_funded`, `deal_completed`,
  `deal_refunded`). If not, see `outbox-backlog.md`.
- `EscrowSyncErrors` clears after its window.

## Escalation

Escalate to engineering on call when: the Escrow.com parties or amount do not
match the deal; the escrow row is terminal but the deal is not; syncs fail for
more than 30 minutes after credentials are confirmed; or the deal is `disputed`
(see `dispute-refer-to-escrow.md`). Contact Escrow.com support when the
transaction state on their dashboard is itself wrong or frozen. Never move money
or force a deal status from Product Exit.

## Related code

- `server/internal/service/escrow.go` (Start, Refresh, HandleWebhook, RunSyncer, SyncOpen, apply, markFunded, markReleased, markRefunded)
- `server/internal/repos/escrow.go` (OpenEscrows, LatestEscrow, UpdateEscrow)
- `server/internal/escrowcom/`
- `server/internal/httpserver/deals.go` (routes and `escrowWebhook`)
- `server/migrations/015_escrow_com.sql`
- `server/internal/metrics/metrics.go`, `deploy/monitoring/alerts.yml`, `docs/MONITORING.md`
