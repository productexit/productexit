-- What a listing sells: a web app, a mobile app, a whole company, a social
-- channel and so on. It is separate from the industry category. Existing
-- products take it from why they have no domain, else they are web apps.
ALTER TABLE products ADD COLUMN asset_type TEXT NOT NULL DEFAULT 'web_app'
    CHECK (asset_type IN ('web_app', 'mobile_app', 'browser_extension', 'api', 'company', 'social_channel', 'other'));

UPDATE products SET asset_type = CASE no_domain_kind
        WHEN 'mobile_app' THEN 'mobile_app'
        WHEN 'browser_extension' THEN 'browser_extension'
        WHEN 'api_only' THEN 'api'
        ELSE 'other' END
 WHERE no_domain_kind IS NOT NULL;

CREATE INDEX products_asset_type_idx ON products (asset_type);

-- A social channel's own facts, one row per social_channel product. Everything
-- is the seller's statement. Money is in the listing's currency, like
-- product_metrics, and is a monthly average.
CREATE TABLE channel_details (
    product_id            UUID PRIMARY KEY REFERENCES products (id) ON DELETE CASCADE,
    platform              TEXT NOT NULL DEFAULT 'youtube' CHECK (platform IN ('youtube')),
    channel_url           TEXT NOT NULL CHECK (char_length(channel_url) BETWEEN 1 AND 200),
    niche                 TEXT NOT NULL CHECK (char_length(niche) BETWEEN 1 AND 80),
    subscribers           BIGINT NOT NULL CHECK (subscribers >= 0),
    monthly_views         BIGINT NOT NULL CHECK (monthly_views >= 0),
    monetized             BOOLEAN NOT NULL,
    brand_account         BOOLEAN NOT NULL,
    active_strikes        SMALLINT NOT NULL CHECK (active_strikes BETWEEN 0 AND 3),
    -- Reused, licensed or AI-generated content, music rights, past strikes.
    content_notes         TEXT NOT NULL DEFAULT '' CHECK (char_length(content_notes) <= 1000),
    monthly_revenue_cents BIGINT NOT NULL CHECK (monthly_revenue_cents >= 0),
    monthly_profit_cents  BIGINT,
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Staff review of a channel's revenue exports. It is a person's check on a
-- date, never "verified revenue": it does not touch product_verifications.
CREATE TABLE channel_revenue_reviews (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id            UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    -- superseded: the seller changed the channel or its revenue after approval.
    status                TEXT NOT NULL DEFAULT 'pending'
                          CHECK (status IN ('pending', 'approved', 'declined', 'withdrawn', 'superseded')),
    -- What the seller claimed when they submitted, so staff decide on fixed figures.
    channel_url           TEXT NOT NULL,
    monthly_revenue_cents BIGINT NOT NULL CHECK (monthly_revenue_cents > 0),
    period_from           DATE NOT NULL,
    period_to             DATE NOT NULL,
    submitted_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at            TIMESTAMPTZ,
    decided_by            UUID REFERENCES users (id) ON DELETE SET NULL,
    -- Shown to the seller when declined.
    reason                TEXT NOT NULL DEFAULT '' CHECK (char_length(reason) <= 1000),
    CHECK (period_from <= period_to)
);
CREATE UNIQUE INDEX channel_revenue_reviews_pending_uidx ON channel_revenue_reviews (product_id) WHERE status = 'pending';
CREATE INDEX channel_revenue_reviews_status_idx ON channel_revenue_reviews (status, submitted_at);
CREATE INDEX channel_revenue_reviews_product_idx ON channel_revenue_reviews (product_id, submitted_at DESC);

-- The exports and screenshots. Private to the seller and staff; in Postgres,
-- like proof-of-funds statements, so they go with the product.
CREATE TABLE channel_revenue_files (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id    UUID NOT NULL REFERENCES channel_revenue_reviews (id) ON DELETE CASCADE,
    file_name    TEXT NOT NULL CHECK (char_length(file_name) BETWEEN 1 AND 200),
    content_type TEXT NOT NULL,
    size_bytes   INTEGER NOT NULL CHECK (size_bytes > 0),
    body         BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX channel_revenue_files_review_idx ON channel_revenue_files (review_id);

-- Off until the Terms, the agreement wording and staff are ready.
INSERT INTO platform_settings (key, value) VALUES ('channel_listings_enabled', 'false')
ON CONFLICT (key) DO NOTHING;
