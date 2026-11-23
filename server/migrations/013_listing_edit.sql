-- Sellers can edit a live listing, fill in the stats buyers see, and add a logo.

-- IF NOT EXISTS: some dev databases already carry logo_file from an earlier,
-- unmerged migration.

-- Logo file name inside the upload directory (empty = none). Served at /api/v1/logos/{productId}.
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS logo_file TEXT NOT NULL DEFAULT '',
    -- Seller-stated monthly costs. When null, costs are summed from the account inventory.
    ADD COLUMN IF NOT EXISTS monthly_costs_cents BIGINT CHECK (monthly_costs_cents >= 0);

-- Self-reported trailing 12-month revenue. When null, the last 12 months of revenue_cents are summed.
ALTER TABLE product_metrics
    ADD COLUMN IF NOT EXISTS trailing_revenue_cents BIGINT CHECK (trailing_revenue_cents >= 0);
