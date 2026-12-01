# Playwright

Two projects, so the CI CSP job does not run the money flows.

| Command | Project | Target |
|---------|---------|--------|
| `npm run test:e2e` | `csp` | Prod web image. CSP lives in nginx, so Vite on :5173 does not exercise it. |
| `npm run test:e2e:money` | `money` (`@money`) | `make dev` by default (`http://localhost:5173`). |

`npm run test:e2e` is what `.github/workflows/ci.yml` runs. It passes `--project=csp`.

## CSP smoke

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml -f docker-compose.smoke.yml up --build -d
cd clients/web && npm run test:e2e
```

`E2E_BASE_URL` overrides the CSP target (default `http://localhost:3000`). `E2E_PASSWORD` overrides the demo password (default `productexit-demo`).

## Money flows

Needs the dev stack (`make dev`): demo users Priya and Marcus, `SKIP_EMAIL_VERIFICATION=true` (signup is already verified), and Turnstile unset (a site key skips the signup test, because the widget cannot be solved here). `listing_review_mode` must stay `off` so publish goes live. The API must not be `APP_ENV=production`: the purchase templates still contain blanks, and production refuses those signatures.

```bash
make dev
cd clients/web && npm run test:e2e:money
```

`E2E_MONEY_URL` overrides the money target. If it is unset, `E2E_BASE_URL` is used, then `http://localhost:5173`.

What runs:

- **Signup → publish.** A new address signs up in the browser, then the test creates a pre-revenue listing and publishes the basic plan. The verify-email link is not clicked: with `SKIP_EMAIL_VERIFICATION` the account is verified, and the raw token is only in the email. The new user row is left in place (deletion is a grace period). The product is removed afterwards.
- **Offer → counter → accept → sign.** A fresh fixed-price listing under the letter-of-intent threshold. Marcus offers, Priya counters, Marcus accepts, both sign in the deal room. The deal is asserted at `awaiting_funding`.
- **Auction bid.** A fresh 3-day auction (the shortest duration the Studio API allows). Marcus bids and the page shows he is leading. The closer is not run: `ends_at` is set from `auction_rules.durationsDays`, not from the request, and waiting out three days would hang the test. The reserve is above the bid, so a later close would not open a deal.

Publishing requires a passed domain check. The API only passes that when a public TXT record matches, so the tests write the same `product_sources` / `product_verifications` rows `CheckDomain` would. That uses `docker compose exec` into the `make dev` Postgres, or `psql` when `E2E_DATABASE_URL` is set. Products that received an offer or a bid are deleted the same way; the Studio API refuses to delete those.

## Escrow stub

Funding, handover and completion run only when `E2E_ESCROW_STUB_URL` is set (for example `http://127.0.0.1:8099`). Without it the offer test stops at `awaiting_funding` and does not call Escrow.com.

```bash
cd clients/web
npm run e2e:escrow-stub
```

Restart the API with the same basic-auth identity and a base URL the server can dial. From Docker (`make dev`):

```bash
ESCROW_API_EMAIL=api@productexit.test \
ESCROW_API_KEY=test-key \
ESCROW_API_BASE=http://host.docker.internal:8099 \
make dev
```

The stub defaults are that email and key (`ESCROW_STUB_PORT` defaults to 8099). If a real Escrow.com key is stored in the admin portal it overrides the environment, and the stub will not be used. `POST /e2e/transactions/:id/fund` and `.../release` move the transaction; the test then uses **Check status** and a reload so the deal room mirrors it.

```bash
E2E_ESCROW_STUB_URL=http://127.0.0.1:8099 npm run test:e2e:money
```

With the stub, the offer test continues: fund → handover (seller marks every asset sent, buyer confirms) → inspection → release → `completed`, and the listing is `sold`.
