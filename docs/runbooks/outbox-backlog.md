# Runbook: email outbox backlog

## When to use

`email_outbox` rows are stuck in `pending` past their `send_after`, or `failed`
rows are accumulating. Transactional email (offers, deals, messages, signed
documents) goes through the outbox. Password reset, address confirmation,
suspension notices and valuation reports are sent directly and are not in it.

## How it works

- `NotificationService.RunSender` runs every 15 seconds in every API instance. It
  claims due rows (`status = 'pending' AND send_after <= now()`, oldest first,
  `FOR UPDATE SKIP LOCKED`), up to 100 per pass.
- On failure the row stays `pending` with a later `send_after`: 1, 2, 4, 8, 16
  minutes after attempts 1 to 5. The 6th failed attempt sets `failed`, with the
  reason in `last_error` (500 characters), and logs `giving up on email`.
- **With no SMTP settings the sender returns before claiming anything.** Rows stay
  `pending` and burn no retries, on purpose, so mail goes out once SMTP is set up.
- Other end states: `sent`, and `skipped` (recipient turned the category off,
  account suspended, address suppressed after a bounce or complaint, unsubscribed
  subscriber, a read `new_message`). Skipped is not a fault.
- A row that panics is treated as a failed attempt, so it cannot block the queue.

## Symptoms

- Alerts (`deploy/monitoring/alerts.yml`): `EmailOutboxStuck` (oldest due row older
  than 15 minutes for 10 minutes, severity page), `EmailOutboxFailedRows` (new
  `failed` rows or `gave_up` failures in an hour), `EmailDeliveryRetries` (more
  than 20 retries in an hour), `EmailOutboxUnreadable`
  (`productexit_email_outbox_up == 0`), `BackgroundLoopStalled/Failing` for
  `email_sender`.
- Metrics: `productexit_email_outbox_rows{status="pending"|"failed"}`,
  `productexit_email_outbox_due_rows`,
  `productexit_email_outbox_oldest_due_age_seconds`,
  `productexit_email_delivery_failures_total{outcome="retry"|"gave_up"}`.
- Users report missing emails.

## Steps

1. Decide which case applies from the metrics: `due_rows` and
   `oldest_due_age_seconds` growing with no failures means the sender is idle or
   SMTP is unset; `retry` increments mean SMTP is refusing; `failed` rows mean
   attempts were exhausted.
2. Check SMTP. Open `/admin/integrations` (admin) and confirm the SMTP host, From
   address and credentials (`SMTP_*`, `EMAIL_FROM`; stored values override env).
   The unconfigured error is "email is not configured: set the SMTP host and From
   address". Send a test from `/admin/emails` (template test) to prove delivery.
3. Look at recent rows without exposing addresses. `/admin/emails` (backed by
   `GET /api/v1/admin/email-deliveries?template=<key>`) lists status, attempts,
   `last_error` and recipient, so keep screenshots and pasted output free of the
   recipient column. In **production** SQL (needs database access), count
   without selecting recipients:
   `SELECT template_key, status, count(*), min(send_after), max(attempts) FROM email_outbox WHERE status IN ('pending','failed') GROUP BY 1, 2 ORDER BY 3 DESC;`
   and for error text:
   `SELECT left(last_error, 120), count(*) FROM email_outbox WHERE status = 'failed' GROUP BY 1 ORDER BY 2 DESC;`
   Never `SELECT` from `users`/`newsletter_subscribers` joins, `data`, or
   `email` into notes: `data` can hold names and listing details.
4. Fix the cause: wrong SMTP credentials or host, provider throttling, a template
   error (`unknown email template` in `last_error`), or the API instances not
   running (`email_sender` loop alerts).
5. Pending rows recover on their own once SMTP works, in at most 100 per pass
   every 15 seconds. Do nothing to them.
6. Requeue `failed` rows only after the cause is fixed. In `/admin/emails`
   (admin, two-factor on), each failed row in Recent deliveries has a
   **Requeue** button, and with a template selected **Requeue all failed ...
   emails** requeues every failed row of that template. Both call
   `POST /api/v1/admin/email-deliveries/requeue` (`{"ids": [...]}` or
   `{"template": "<key>"}`), handled by `AdminService.RequeueFailedEmails`:
   only rows that are `failed` **and created in the last 7 days** move (to
   `pending`, attempts 0, `last_error` cleared, due now), at most 500 per call
   (repeat for more), and each one writes an `email.requeued` audit row with
   the row id and template, never the recipient. Older rows are left failed on
   purpose: they may be stale (offers, auctions), and `dedupe_key` stops the
   event from being queued again, so a fresh email cannot be created for the
   same event. Record the count (the response's `requeued`) and the reason in
   the incident log, not the recipients.
7. Do not requeue `skipped` rows. Suppressed addresses are cleared by an admin
   with `POST /api/v1/admin/users/{id}/email-suppression/clear`, which does not
   resend old mail.

## Verification

- `oldest_due_age_seconds` returns to near zero and `due_rows` drains.
- `failed` count stops growing (`EmailOutboxFailedRows` clears after an hour).
- The requeued rows reach `sent` (re-run the grouped query from step 3).
- `email_sender` shows a recent `last_success` in `productexit_loop_*`.

## Escalation

Escalate to engineering when `email_outbox_up == 0`, the sender loop is stalled
on all instances, rows fail with errors other than SMTP delivery, or more than a
few hundred rows need requeueing. Escalate to the SMTP/Resend provider for
throttling or account blocks.

## Related code

- `server/internal/service/notifications.go` (RunSender, SendDue, failEmail, deliver, constants `maxEmailAttempts`, `emailRetryBase`, `sendBatchLimit`)
- `server/internal/service/notify.go` (enqueue, dedupe keys)
- `server/internal/repos/notifications.go` (ClaimDueEmail, MarkEmailFailed, RecentDeliveries)
- `server/internal/metrics/outbox.go`, `server/internal/mailer/mailer.go`
- `server/internal/httpserver/notifications.go` (`listEmailDeliveries`)
- `server/internal/service/outbox_requeue.go`, `server/internal/repos/outbox_requeue.go` (requeue)
- `deploy/monitoring/alerts.yml`, `docs/MONITORING.md`
