# k6 load tests (launch-readiness T-4)

Run these against **staging only**, with a **dedicated test account**. Never run them against production: they generate heavy traffic, and `auction-bid.js` writes real bids and moves an auction's end time.

Install k6 (https://k6.io/docs/get-started/installation/), then from this folder:

```
k6 run -e BASE_URL=https://<staging-host> search.js
k6 run -e BASE_URL=https://<staging-host> listing-detail.js
k6 run -e BASE_URL=https://<staging-host> -e LISTING_ID=<auction uuid> \
       -e K6_EMAIL="$K6_EMAIL" -e K6_PASSWORD="$K6_PASSWORD" auction-bid.js
```

Credentials come only from the environment. Do not put them in files. Default `BASE_URL` is `http://localhost:8080`.

## Thresholds

Each script fails the run if `http_req_failed` is 1% or more, or p95 latency is over its limit (search 800 ms, detail 600 ms, bid 1500 ms). **These are starting points, not agreed SLOs**: tune them after the first staging run.

## auction-bid.js

Tests the anti-sniping extension (`server/internal/service/auctions.go`, `extendedEnd`): a bid with under `extendMinutes` (default 10) left moves `ends_at` to bid time plus that window. The script checks that `ends_at` never moves backwards, that in-window bids extend it correctly, and that concurrent bids stay strictly increasing. Lost races (`BID_TOO_LOW`, auction ended, rate limited) are counted, not failed.

Setup for the run:
- Create a staging auction whose `ends_at` is a few minutes away (the extension only applies in the last `extendMinutes`). The test account must not be the seller and needs a verified email and no MFA.
- The `bids_user` rate limit is 60 bids per hour per account. Raise it for the run in `platform_settings.rate_limits` (for example `{"bids_user": {"limit": 5000, "windowSeconds": 3600}}`) and restore it afterwards.
- Set `EXTEND_MINUTES` if `auction_rules.extendMinutes` is not 10. `VUS` and `DURATION` are optional.

## Cleaning up

`search.js` and `listing-detail.js` create no data (detail uses `?view=0`; with `RECORD_VIEWS=1` it writes `listing_views` rows, delete them for the test listings afterwards).

Bids cannot be removed through the API, so the bid test needs a manual clean-up on the staging database (`teardown` prints the final state):
1. Delete the dedicated test auction listing, or delete its `bids` rows and reset `current_bid_cents`, `high_bidder_id`, `bid_count` and `ends_at` on the `listings` row.
2. Delete the test account's `audit_log` and `notifications` rows for those bids if you want a clean slate, and clear any `email_outbox` rows queued by bid notifications.
3. Restore `platform_settings.rate_limits`.
