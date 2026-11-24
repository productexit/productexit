# 15 · Expanded SaaS metrics

**Priority:** P1 · **Size:** M · **Depends on:** 14

## Goal

Listings show the metrics SaaS buyers price on: churn, net revenue retention, average revenue per user (ARPU), lifetime value (LTV), customer acquisition cost (CAC), growth rate and customer concentration. They are verified where a connector exists and clearly labelled where self-reported.

## Current state

- `product_metrics` holds only `mrr_cents`, `revenue_cents` and `paying_customers` per month and source.
- `PUT /studio/products/{id}/stats` writes a self-reported row for the current month. `products.monthly_costs_cents` and the account-inventory total give costs.
- `repos/stats.go` and `listing_detail.go` derive some figures already. Check what they derive before adding columns, to avoid duplicates.

## Stories

### 15.1 Store more metrics

**Acceptance criteria**
- A new migration adds nullable columns to `product_metrics`:
  - `new_mrr_cents`, `expansion_mrr_cents`, `contraction_mrr_cents`, `churned_mrr_cents`, `reactivation_mrr_cents`
  - `customers_start`, `customers_new`, `customers_churned`
  - `top_customer_share_bps`, `top10_customer_share_bps`
  - `marketing_spend_cents`
  - `profit_cents` (revenue minus costs)
- Connector sources fill them automatically (epic 14). The self-reported flow lets the seller enter only the totals plus optional churned MRR, new customers and marketing spend.

### 15.2 Derived metrics on the listing

*As a buyer, I want standard SaaS ratios computed the same way on every listing, so that I can compare them.*

**Acceptance criteria.** Pure Go functions in `internal/saasmetrics`, each with tests and a written definition shown in a tooltip:

| Metric | Definition |
|---|---|
| MRR growth (3/6/12 mo) | compounded monthly growth over the window |
| Gross MRR churn | churned + contraction MRR ÷ starting MRR (monthly, trailing 3-month average) |
| Net revenue retention (NRR) | (start + expansion + reactivation − contraction − churned) ÷ start, annualised |
| Logo churn | customers churned ÷ customers at start |
| ARPU | MRR ÷ paying customers |
| LTV | ARPU × gross margin ÷ logo churn (shown as "n/a" when churn is 0) |
| CAC | marketing spend ÷ new customers (self-reported, labelled) |
| Annual profit | trailing 12 months (TTM) revenue − TTM costs |
| Customer concentration | top customer share and top-10 share |

- The listing page gets a "Metrics" panel with these figures. Each shows a source badge (Verified, Self-reported or Partial).
- **NDA:** these figures are part of the `financials` section. `MaskDetail` must strip them when financials are hidden. Add test cases.
- A metric is hidden rather than shown as 0 when there isn't enough data (fewer than 3 months).

### 15.3 Metrics filters and sort

**Acceptance criteria**
- Marketplace filters: churn below X%, NRR above X%, growth above X%, profit margin above X%, and a "Verified" toggle.
- Sort options: profit and growth. The SQL respects `ndaHidesSQL` (listings with hidden financials are left out of metric filters and sorted last, as MRR sort already does).

### 15.4 Revenue breakdown chart

**Acceptance criteria**
- The listing MRR chart gains a stacked view (new, expansion, contraction, churned) for months that have that data, and a revenue vs. costs vs. profit view.
- Follow `dataviz` conventions already in use. No new chart library unless the existing one can't do stacked bars.

## Out of scope

- Cohort retention matrices (follow-up once Stripe import has run for a while).
