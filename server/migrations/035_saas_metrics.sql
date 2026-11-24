-- Expanded SaaS metrics. Connector rows fill all of these; self-reported rows
-- may carry only churned MRR, new customers and marketing spend.
ALTER TABLE product_metrics
    ADD COLUMN new_mrr_cents          BIGINT CHECK (new_mrr_cents >= 0),
    ADD COLUMN expansion_mrr_cents    BIGINT CHECK (expansion_mrr_cents >= 0),
    ADD COLUMN contraction_mrr_cents  BIGINT CHECK (contraction_mrr_cents >= 0),
    ADD COLUMN churned_mrr_cents      BIGINT CHECK (churned_mrr_cents >= 0),
    ADD COLUMN reactivation_mrr_cents BIGINT CHECK (reactivation_mrr_cents >= 0),
    ADD COLUMN customers_start        INTEGER CHECK (customers_start >= 0),
    ADD COLUMN customers_new          INTEGER CHECK (customers_new >= 0),
    ADD COLUMN customers_churned      INTEGER CHECK (customers_churned >= 0),
    ADD COLUMN top_customer_share_bps   INTEGER CHECK (top_customer_share_bps BETWEEN 0 AND 10000),
    ADD COLUMN top10_customer_share_bps INTEGER CHECK (top10_customer_share_bps BETWEEN 0 AND 10000),
    ADD COLUMN marketing_spend_cents  BIGINT CHECK (marketing_spend_cents >= 0),
    ADD COLUMN profit_cents           BIGINT;

-- Derived ratios, recomputed from product_metrics by saasmetrics whenever
-- metrics change. Marketplace filters and sorts read this; NULL means hidden
-- (not enough data), never zero.
CREATE TABLE product_metric_summary (
    product_id          UUID PRIMARY KEY REFERENCES products (id) ON DELETE CASCADE,
    gross_churn_bps     INTEGER,
    nrr_bps             INTEGER,
    growth_bps          INTEGER,
    margin_bps          INTEGER,
    annual_profit_cents BIGINT,
    verified            BOOLEAN NOT NULL DEFAULT false,
    computed_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
