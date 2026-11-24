# 16 · Valuation tool

**Priority:** P1 · **Size:** M · **Depends on:** 15

## Goal

A free, public "What is my SaaS worth?" calculator. It brings sellers in from search and leads them into creating a listing. Inside Studio, it suggests an asking price.

## Stories

### 16.1 Public calculator

*As a founder considering a sale, I want a quick valuation range without signing up.*

**Acceptance criteria**
- Public page `/valuation`. Inputs: TTM revenue, current MRR, 12-month growth %, monthly churn %, profit margin %, business age, owner hours per week, customer concentration, category, and whether revenue is verified.
- Output: a low, mid and high valuation, the implied multiple of annual revenue and of annual profit, and the 3–5 factors that moved the multiple most ("Low churn: +0.4×").
- The model lives in `internal/valuation` as a pure, versioned function (`ModelV1`) with coefficients in `platform_settings.valuation_model`, so they can be tuned without a deploy. Table-driven tests.
- Base multiples come from sold Sellbility listings once there are enough (epic 29) and from documented public benchmarks until then. The page cites the method and says "not financial advice".
- `POST /api/v1/valuation` (public, rate limited 30/hour per IP) returns the result. Inputs are not stored unless the user signs up.

### 16.2 Lead capture

*As the platform, I want the calculator to turn visitors into sellers.*

**Acceptance criteria**
- After the result: "Get the full report by email" (email field plus marketing consent checkbox) and "List your SaaS". The latter opens signup and then `/studio/listings/new` with the inputs pre-filled.
- `valuation_leads (id, email, inputs JSONB, result JSONB, consent_marketing, created_at, converted_user_id)` is visible to admins.
- The report email (`valuation_report`) shows the inputs, the range, the factors and a call to action.

### 16.3 Suggested price in Studio

*As a seller setting a price, I want a data-based suggestion.*

**Acceptance criteria**
- `price-card.tsx` shows "Suggested range: $X–$Y", computed from the product's stored metrics (verified first). It updates when the metrics change and explains the main factors.
- A notice appears when the asking price is above the high end ("Listings priced above range sell N% slower", once there's data).

## Out of scope

- A paid in-depth valuation report (epic 23).
