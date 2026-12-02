// T-4: marketplace search load. GET /api/v1/listings with realistic filters.
// Read-only and public: creates no data. Run against STAGING only (see README.md).
//
//   k6 run -e BASE_URL=https://staging.example.com search.js
import http from 'k6/http';
import { check, sleep } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

// Filter combinations a buyer might use. Names match parseListingFilter
// (server/internal/httpserver/listings.go). Edit freely.
const SEARCHES = [
  'limit=24',
  'limit=24&sort=newest',
  'limit=24&sort=price_asc&maxPriceCents=5000000',
  'limit=24&sort=mrr_desc&revenueVerified=true',
  'limit=24&listingType=auction&sort=ending_soon',
  'limit=24&minPriceCents=1000000&maxPriceCents=20000000&sort=price_desc',
  'limit=24&q=analytics',
  'limit=24&maxChurn=5&minGrowth=0&sort=growth_desc',
  'limit=24&sort=profit_desc&minMargin=20',
  'limit=24&offset=24&sort=newest',
];

export const options = {
  stages: [
    { duration: '30s', target: 20 },
    { duration: '2m', target: 50 },
    { duration: '30s', target: 0 },
  ],
  // Starting points, not agreed SLOs. Tune after the first staging run.
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<800'],
  },
};

export default function () {
  const qs = SEARCHES[Math.floor(Math.random() * SEARCHES.length)];
  const res = http.get(`${BASE_URL}/api/v1/listings?${qs}`, { tags: { name: 'GET /listings' } });
  check(res, {
    'status 200': (r) => r.status === 200,
    'has listings array': (r) => Array.isArray(r.json('listings')),
  });
  sleep(Math.random() * 2 + 0.5);
}

// Nothing to clean up: this script only reads.
export function teardown() {}
