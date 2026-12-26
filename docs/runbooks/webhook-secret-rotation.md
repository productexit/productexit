# Rotating webhook secrets and tokens

Scope: the secrets that authenticate **incoming** webhooks. Rotating `JWT_SECRET` or `SETTINGS_ENCRYPTION_KEY` is a different procedure (the second one re-encrypts every stored integration value) and is not covered here.

## How the app reads these values

- Each secret is an entry in `integrations.Defs`. Admin portal -> Integrations (`PUT /api/v1/admin/integrations`, admins only) stores it AES-GCM encrypted in `integration_settings`. **A stored value overrides the environment variable of the same name.** Saving an empty value deletes the override, so the environment variable applies again.
- Secrets are never shown back (the portal shows a masked hint only). The audit log records `integrations.updated` with the key names and which were cleared, never values.
- Services call `Settings.Get` on every request. The store re-reads the table when its cache is older than 10 seconds, so a portal change reaches every API instance within about 10 seconds with no restart. A change to an **environment variable** needs a restart or redeploy, and does nothing if a stored override exists for that key. Check the portal first: if the row says the source is the portal, edit it there.
- Webhook routes (all under `/api/v1/webhooks/`, public, no bearer token) answer 401 on a bad or missing signature. With no secret set, production answers 401 too. Unsigned deliveries are accepted only when `APP_ENV` is not `production`.
- Failed deliveries show up in `productexit_http_requests_total{route=~"/api/v1/webhooks/.*"}` and in the `productexit-webhooks` alerts (`deploy/monitoring/alerts.yml`: any 5xx in 15 min, more than 5 4xx in 30 min).

## General procedure

Signed providers verify with one secret at a time, so there is a short window where one side is ahead of the other (Escrow.com is the exception: the app accepts a current and a previous token, see its section). Pick a quiet period, do the steps in the order below, and use the provider's redelivery to replay anything refused in the gap.

1. Read the provider's section below. Where the provider can show both old and new signatures (Stripe, Svix/Resend), use that.
2. Change the secret, then confirm with the "Confirm" step.
3. Replay failed deliveries from the provider dashboard for the window between the two changes.

## Per secret

### Stripe webhook: `STRIPE_WEBHOOK_SECRET`
Endpoint `/api/v1/webhooks/stripe`. It carries billing events and `identity.*` events (identity verification); both use this one secret. The signature check accepts any matching `v1` signature in the `Stripe-Signature` header, and rejects timestamps outside the tolerance (a few minutes).

1. In Stripe (Developers -> Webhooks -> the endpoint), **roll the signing secret** and keep the old one valid for the overlap period Stripe offers. While both are valid, Stripe signs with both.
2. Copy the new `whsec_...` into Admin -> Integrations -> Stripe -> Webhook signing secret and save. Wait 10-15 seconds.
3. Confirm, then let the old secret expire on the Stripe side.

If you cannot use the overlap, expect refusals (401) between steps 1 and 2. Stripe retries failed deliveries, and billing applies each event id once (`stripe_events_processed`), so replays are safe. `/billing/return` also re-reads the checkout session from Stripe, so a paying customer is not stranded by a missed webhook.

### Stripe Connect webhook: `STRIPE_CONNECT_WEBHOOK_SECRET`
Used only if Connect OAuth is set up; sellers normally paste a read-only key, which has no webhook. Endpoint `/api/v1/webhooks/stripe/connect`. Only `account.application.deauthorized` does anything (it disconnects that seller's revenue source). Same roll procedure as above, with the Connect endpoint's secret and the portal field "Connect webhook signing secret". A missed deauthorization is not lost for good: the next daily import with the revoked token disconnects the source (`ErrRevoked`). The Connect secret is separate from the platform key `STRIPE_SECRET_KEY`.

### Resend: `RESEND_WEBHOOK_SECRET`
Endpoint `/api/v1/webhooks/resend` (Svix-signed bounce and complaint events). Verification reads `svix-id`, `svix-timestamp`, `svix-signature` (or the `webhook-*` equivalents) and refuses timestamps older than 5 minutes. Required in production.

1. In Resend (Webhooks -> the endpoint), rotate or recreate the signing secret to get a new `whsec_...`.
2. Paste it into Admin -> Integrations -> Resend and save immediately after step 1.
3. Replay any failed deliveries from the Resend dashboard. The app refuses signatures whose timestamp is more than 5 minutes old (401 "timestamp is too old"), so if a replay is refused for that reason, check the dashboard's retry produces a freshly signed delivery.
Gap risk: a bounce or complaint that is lost means that address is not suppressed until the next event for it, so the app may keep mailing a bad address. Check bounces in the Resend dashboard for the gap and clear or set suppression by hand if needed. Duplicates are harmless (same `svix-id` is stored once).

### Escrow.com: `ESCROW_WEBHOOK_TOKEN` (path token, not a signature)
Endpoint `/api/v1/webhooks/escrowcom/<token>`. Escrow.com webhooks are **unsigned**: the path token is the only check, and the body is only used to pick which transaction to re-fetch from the Escrow.com API. Treat the token as a password: it must be a long random string, and nginx's access log must stay off for this path (`nginx.conf`) because it would record it (the Go error scrubber already masks it).

The app accepts two tokens: `ESCROW_WEBHOOK_TOKEN` (current) and `ESCROW_WEBHOOK_TOKEN_PREVIOUS` (only while rotating). Both are compared in constant time on every delivery (`webhookTokenMatches`, `service/escrow.go`); an empty previous token matches nothing, and the previous token alone never opens the endpoint. So the rotation has no gap:

1. Generate a new random token (for example `openssl rand -base64 32 | tr '+/' '-_' | tr -d '='` so it is URL safe).
2. In Admin -> Integrations -> Escrow.com, copy the current **Webhook token** into **Previous webhook token**, put the new token in **Webhook token**, and save. Wait 10-15 seconds. Both URLs are now accepted. (With environment variables instead: set `ESCROW_WEBHOOK_TOKEN_PREVIOUS` to the old value and `ESCROW_WEBHOOK_TOKEN` to the new one, then redeploy.)
3. In the Escrow.com account, change the webhook URL to `<site>/api/v1/webhooks/escrowcom/<new token>`.
4. Confirm a delivery on the new URL is accepted (below), then **clear Previous webhook token** (save it empty in the portal, or unset the env var and redeploy). From then on the old URL answers 401. Until you clear it, the startup report (`integrations.Report`) logs the escrow integration at warn level with "ESCROW_WEBHOOK_TOKEN_PREVIOUS is set".

After a **leaked** token, skip the overlap: put the new token in Webhook token with Previous left empty, then update Escrow.com straight away. Deliveries in that short gap are refused, but nothing is lost: `EscrowService.RunSyncer` (every 5 minutes, every instance) and `POST /deals/{id}/escrow/refresh` re-read every pending or funded transaction. A leaked token only lets someone make the server re-fetch a transaction (state always comes from the Escrow.com API, so they cannot change a status); check the 4xx alert afterwards.

Rollback: put the old token back in Webhook token (or in Previous, to accept both again).

With no token set, production answers 401 to every delivery; outside production an empty token is accepted.

### Checkr: `CHECKR_WEBHOOK_SECRET`
Endpoint `/api/v1/webhooks/checkr`, verified against `X-Checkr-Signature`. The portal help text says this is the partner app's **client secret**, so the same value is the credential for the Checkr partner app. Rotating it in Checkr may affect more than webhooks: confirm with Checkr what changes before you do it.

1. Get the new secret from Checkr.
2. Save it in Admin -> Integrations -> Checkr -> Webhook secret.
3. Redeliver failed events from the Checkr dashboard if offered. Gap risk: a `clear` report result is not applied, so the green check is delayed for the people affected. Ask those users to retry or re-run once the secret is live.

### GitHub: `GITHUB_WEBHOOK_SECRET`
Endpoint `/api/v1/webhooks/github`, verified against `X-Hub-Signature-256`. GitHub signs with one secret, so there is no overlap.

1. In the GitHub App settings, set the new webhook secret.
2. Save the same value in Admin -> Integrations -> GitHub -> Webhook secret immediately.
3. In the app's Advanced tab, redeliver failed deliveries for the gap. Gap risk: only `installation` deleted and `installation_repositories` removed events act. Missing one leaves a repository linked after the seller removed it. The 15-minute `RunSyncer` records sync failures on the row (`sync_error`), so look there if a repo vanished from GitHub but is still linked.

## Confirm deliveries are accepted

- Provider dashboard: send a test or redeliver one recent event. Expect HTTP 200.
- Metrics: `productexit_http_requests_total{route="/api/v1/webhooks/<name>"}` shows status 200 climbing and no new 401. (Metrics are at `/metrics` behind `METRICS_TOKEN`; see `docs/MONITORING.md`.)
- Alerts: the `productexit-webhooks` rules should clear.
- Admin -> Integrations: the row shows the secret as set (source portal or env).
- Startup log: `integrations.Report` warns about a missing webhook secret on boot.

## Rollback

Put the previous value back in the portal (or clear the override to fall back to the environment variable). Providers that no longer honour the old secret need their side reverted too.
