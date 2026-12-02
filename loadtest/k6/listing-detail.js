// T-4: listing detail load. GET /api/v1/listings/{id}, ids discovered in setup().
// Read-only. ?view=0 stops the request counting as a page view, so seller
// analytics (listing_views) are not polluted. Set RECORD_VIEWS=1 to count them
// (that WRITES rows to listing_views; see README cleanup).
//
//   k6 run -e BASE_URL=https://staging.example.com listing-detail.js
import http from 'k6/http';
import { check, sleep, fail } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const VIEW = __ENV.RECORD_VIEWS === '1' ? '' : '?view=0';

export const options = {
  stages: [
    { duration: '30s', target: 20 },
    { duration: '2m', target: 50 },
    { duration: '30s', target: 0 },
  ],
  // Starting points, not agreed SLOs.
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<600'],
  },
};

export function setup() {
  const res = http.get(`${BASE_URL}/api/v1/listings?limit=50`);
  if (res.status !== 200) fail(`search returned ${res.status}`);
  const ids = (res.json('listings') || []).map((l) => l.id);
  if (ids.length === 0) fail('no published listings to test against');
  return { ids };
}

export default function (data) {
  const id = data.ids[Math.floor(Math.random() * data.ids.length)];
  const res = http.get(`${BASE_URL}/api/v1/listings/${id}${VIEW}`, { tags: { name: 'GET /listings/{id}' } });
  check(res, {
    'status 200': (r) => r.status === 200,
    'listing id matches': (r) => r.json('listing.id') === id,
  });
  sleep(Math.random() * 2 + 0.5);
}

// Nothing to clean up unless RECORD_VIEWS=1 (see README).
export function teardown() {}
