-- Marketplace: products, listings, and the signals buyers browse by.

-- What a seller built. Exists before, and independently of, a listing.
CREATE TABLE products (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id      UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    name          TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    tagline       TEXT NOT NULL CHECK (char_length(tagline) <= 160),
    description   TEXT NOT NULL DEFAULT '',
    category      TEXT NOT NULL CHECK (category IN (
                      'developer_tools', 'horizontal_b2b', 'vertical_saas',
                      'fintech', 'marketing_sales', 'ai_saas')),
    billing_model TEXT NOT NULL CHECK (billing_model IN ('subscription', 'usage_based', 'seat_based')),
    stage         TEXT NOT NULL CHECK (stage IN ('pre_revenue', 'post_revenue')),
    tech_stack    TEXT[] NOT NULL DEFAULT '{}',
    website_url   TEXT,
    started_on    DATE NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX products_owner_id_idx ON products (owner_id);
CREATE INDEX products_tech_stack_idx ON products USING GIN (tech_stack);

-- Monthly metric snapshots. Rows from a connector carry its source; the
-- marketplace card shows the most recent period.
CREATE TABLE product_metrics (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id       UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    period           DATE NOT NULL CHECK (period = date_trunc('month', period)::date),
    mrr_cents        BIGINT NOT NULL DEFAULT 0 CHECK (mrr_cents >= 0),
    revenue_cents    BIGINT NOT NULL DEFAULT 0 CHECK (revenue_cents >= 0),
    paying_customers INTEGER NOT NULL DEFAULT 0 CHECK (paying_customers >= 0),
    source           TEXT NOT NULL CHECK (source IN ('self_reported', 'stripe', 'paddle', 'lemon_squeezy')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (product_id, period, source)
);

-- Pre-revenue traction (waitlist size, GitHub stars, beta users, ...).
CREATE TABLE traction_signals (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    label      TEXT NOT NULL CHECK (char_length(label) BETWEEN 1 AND 40),
    value      BIGINT NOT NULL CHECK (value >= 0),
    position   SMALLINT NOT NULL DEFAULT 0,
    UNIQUE (product_id, label)
);

-- Platform-run checks shown as badges and used as marketplace filters.
CREATE TABLE product_verifications (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id  UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('revenue', 'code_scan', 'domain')),
    status      TEXT NOT NULL CHECK (status IN ('pending', 'passed', 'failed')),
    detail      TEXT NOT NULL DEFAULT '',
    verified_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (product_id, kind)
);

-- A product offered for sale.
CREATE TABLE listings (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id         UUID NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    status             TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'under_offer', 'sold', 'withdrawn')),
    asking_price_cents BIGINT NOT NULL CHECK (asking_price_cents > 0),
    currency           CHAR(3) NOT NULL DEFAULT 'USD',
    published_at       TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status = 'draft' OR published_at IS NOT NULL)
);

-- A product can have at most one live listing at a time.
CREATE UNIQUE INDEX listings_one_active_per_product
    ON listings (product_id) WHERE status IN ('draft', 'published', 'under_offer');
CREATE INDEX listings_published_idx ON listings (published_at DESC) WHERE status = 'published';
