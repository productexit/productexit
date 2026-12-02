// T-4: bidding in the final minutes, with many VUs contending for one auction.
//
// WHAT IS BEING TESTED: the anti-sniping extension. In
// server/internal/service/auctions.go, PlaceBidIn locks the listing row
// (repos.LockListing), checks amount >= MinNextBid, then extendedEnd() runs:
// if a bid lands with less than ExtendMinutes (default 10, platform_settings
// auction_rules) left, ends_at becomes bid-time + ExtendMinutes; otherwise it
// is unchanged. So ends_at must never move backwards, never exceed
// last-bid-time + ExtendMinutes while in the window, and bids must be strictly
// increasing even with many concurrent VUs.
//
// Bid amount: MinNextBid = startingBid when there are no bids, else
// current + max(minIncrementCents (10000), 2% rounded up to whole dollars).
// Each VU reads minNextBidCents from GET /listings/{id}, then bids that amount
// plus a small random jitter. Losing a race is EXPECTED: 400 BID_TOO_LOW (or
// 409 once the auction has ended) is counted as a contention outcome, not a failure.
//
// Constraints: the rate limit "bids_user" is 60 bids/hour per account, and the
// seller cannot bid on their own auction. One test account therefore tops out
// at 60 accepted+rejected bids/hour; 429 is counted separately. On staging,
// raise platform_settings.rate_limits.bids_user for the run and restore it.
// Use an auction whose ends_at is a few minutes ahead (set via staging DB or
// create a short auction), and an account with a verified email.
//
//   k6 run -e BASE_URL=https://staging.example.com -e LISTING_ID=<uuid> \
//          -e K6_EMAIL=... -e K6_PASSWORD=... auction-bid.js
// Credentials come only from the environment; never hard-code them.
import http from 'k6/http';
import { check, sleep, fail } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const LISTING_ID = __ENV.LISTING_ID;
const EXTEND_MINUTES = Number(__ENV.EXTEND_MINUTES || 10); // must match auction_rules.extendMinutes
const SKEW_MS = 5000; // allowed client/server clock and network skew

const bidAccepted = new Counter('bid_accepted');
const bidTooLow = new Counter('bid_lost_race_too_low');
const bidEnded = new Counter('bid_auction_ended');
const bidRateLimited = new Counter('bid_rate_limited');
const bidOther = new Counter('bid_unexpected_status');
const extensionViolations = new Counter('anti_sniping_violations');
const bidDuration = new Trend('bid_duration', true);

export const options = {
  scenarios: {
    final_minutes: {
      executor: 'constant-vus',
      vus: Number(__ENV.VUS || 30),
      duration: __ENV.DURATION || '3m',
    },
  },
  // Starting points, not agreed SLOs. 4xx from lost races/rate limits are
  // expected, so http_req_failed only counts 5xx and network errors here.
  thresholds: {
    http_req_failed: ['rate<0.01'],
    bid_duration: ['p(95)<1500'],
    anti_sniping_violations: ['count==0'],
    bid_unexpected_status: ['count==0'],
  },
};

// 4xx are expected outcomes in this test; only 5xx counts as a failed request.
http.setResponseCallback(http.expectedStatuses({ min: 200, max: 499 }));

function login() {
  const res = http.post(
    `${BASE_URL}/api/v1/auth/login`,
    JSON.stringify({ email: __ENV.K6_EMAIL, password: __ENV.K6_PASSWORD }),
    { headers: { 'Content-Type': 'application/json' }, tags: { name: 'POST /auth/login' } },
  );
  if (res.status !== 200 || !res.json('accessToken')) {
    fail(`login failed (${res.status}); MFA accounts are not supported, use a dedicated test account`);
  }
  return res.json('accessToken');
}

export function setup() {
  if (!LISTING_ID) fail('set LISTING_ID to the auction listing uuid');
  if (!__ENV.K6_EMAIL || !__ENV.K6_PASSWORD) fail('set K6_EMAIL and K6_PASSWORD');
  const token = login(); // once, so the login_ip limit (20 / 15 min) is not hit
  const d = http.get(`${BASE_URL}/api/v1/listings/${LISTING_ID}?view=0`);
  if (d.status !== 200 || !d.json('listing.auction')) fail('LISTING_ID is not a readable auction');
  const endsAt = d.json('listing.auction.endsAt');
  console.log(`auction ends_at at start: ${endsAt}, bids so far: ${d.json('listing.auction.bidCount')}`);
  return { token, startEndsAt: Date.parse(endsAt) };
}

let lastEndsAt = 0; // per-VU; ends_at must never move backwards

export default function (data) {
  const auth = { Authorization: `Bearer ${data.token}`, 'Content-Type': 'application/json' };
  const d = http.get(`${BASE_URL}/api/v1/listings/${LISTING_ID}?view=0`, {
    headers: auth, tags: { name: 'GET /listings/{id}' },
  });
  if (d.status !== 200) { bidOther.add(1); sleep(1); return; }
  const a = d.json('listing.auction');
  if (!a || !a.open) { bidEnded.add(1); sleep(2); return; }

  const endsMs = Date.parse(a.endsAt);
  if (lastEndsAt && endsMs + SKEW_MS < lastEndsAt) extensionViolations.add(1);
  lastEndsAt = Math.max(lastEndsAt, endsMs);

  // Smallest legal amount, plus up to $50 of jitter so concurrent VUs collide
  // at different values. Whole-dollar steps, integer cents.
  const amount = a.minNextBidCents + Math.floor(Math.random() * 6) * 1000;
  const sentAt = Date.now();
  const res = http.post(`${BASE_URL}/api/v1/listings/${LISTING_ID}/bids`,
    JSON.stringify({ amountCents: amount }), { headers: auth, tags: { name: 'POST /bids' } });
  bidDuration.add(res.timings.duration);

  if (res.status === 201) {
    bidAccepted.add(1);
    const newEnd = Date.parse(res.json('listing.auction.endsAt'));
    // Anti-sniping: if the bid landed in the final window, the new end must be
    // about now + EXTEND_MINUTES; otherwise it must not have moved backwards.
    const windowMs = EXTEND_MINUTES * 60000;
    const wasInWindow = endsMs - sentAt < windowMs;
    const ok = newEnd + SKEW_MS >= endsMs &&
      (!wasInWindow || (newEnd >= sentAt + windowMs - SKEW_MS && newEnd <= Date.now() + windowMs + SKEW_MS));
    if (!ok) extensionViolations.add(1);
    check(res, { 'extension rule held': () => ok });
    lastEndsAt = Math.max(lastEndsAt, newEnd);
  } else if (res.status === 400 && res.json('error.code') === 'BID_TOO_LOW') {
    bidTooLow.add(1);
  } else if (res.status === 409) {
    bidEnded.add(1);
  } else if (res.status === 429) {
    bidRateLimited.add(1);
  } else {
    bidOther.add(1);
  }
  sleep(Math.random() * 1.5 + 0.2);
}

// Bids cannot be deleted through the API. Cleanup is a staging DB step, see
// README.md ("Cleaning up"). The final state is printed to help with that.
export function teardown(data) {
  const d = http.get(`${BASE_URL}/api/v1/listings/${LISTING_ID}?view=0`);
  console.log(`final: bids=${d.json('listing.auction.bidCount')} current=${d.json('listing.auction.currentBidCents')} ends_at=${d.json('listing.auction.endsAt')}`);
  console.log(`started with ends_at ${new Date(data.startEndsAt).toISOString()}. Now reset the test auction (README).`);
}
