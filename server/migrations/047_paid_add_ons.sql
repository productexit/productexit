-- Paid add-ons (epic 23): valuation reports, assisted due diligence, managed sales.

-- Catalog rows. They are unsynced until an admin saves them to Stripe, so
-- they can't be bought before then (same as the other catalog entries).
INSERT INTO billing_products (key, name, description, kind, amount_cents, currency, metadata) VALUES
    ('valuation_report', 'Valuation report', 'A detailed valuation of one listing, with comparable sales, a sensitivity table and recommendations.',
     'one_time', 14900, 'usd', '{"subject": "listing"}'),
    ('dd_review', 'Assisted due diligence', 'A Product Exit reviewer checks the data room for one deal in due diligence.',
     'one_time', 49900, 'usd', '{"subject": "user"}')
ON CONFLICT (key) DO NOTHING;

-- A frozen report: generated once from verified metrics, never changed after.
CREATE TABLE valuation_reports (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id    UUID NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    owner_id      UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    model_version TEXT NOT NULL,
    payload       JSONB NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX valuation_reports_product_idx ON valuation_reports (product_id, created_at DESC);

-- A paid one-time purchase is used up once it has reviewed a deal.
ALTER TABLE entitlements ADD COLUMN consumed_at TIMESTAMPTZ;

-- Assisted due diligence. One open request per deal.
CREATE TABLE service_requests (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind                TEXT NOT NULL CHECK (kind IN ('dd_review')),
    user_id             UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    deal_id             UUID NOT NULL REFERENCES deals (id) ON DELETE RESTRICT,
    entitlement_id      UUID REFERENCES entitlements (id) ON DELETE SET NULL,
    status              TEXT NOT NULL DEFAULT 'requested'
                        CHECK (status IN ('requested', 'in_progress', 'delivered', 'cancelled')),
    assignee_id         UUID REFERENCES users (id) ON DELETE SET NULL,
    -- The seller must agree before the reviewer can open the data room.
    seller_consented_at TIMESTAMPTZ,
    notes               TEXT NOT NULL DEFAULT '' CHECK (char_length(notes) <= 4000),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX service_requests_open_idx ON service_requests (deal_id, kind)
    WHERE status IN ('requested', 'in_progress');
CREATE INDEX service_requests_assignee_idx ON service_requests (assignee_id) WHERE status = 'in_progress';

CREATE TABLE service_deliverables (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id   UUID NOT NULL REFERENCES service_requests (id) ON DELETE CASCADE,
    filename     TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 200),
    content_type TEXT NOT NULL,
    data         BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Managed sales: a lead from a seller above the threshold, a per-listing fee
-- set by an admin, and a broker who can read that listing's inquiries.
CREATE TABLE managed_sale_leads (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id         UUID REFERENCES listings (id) ON DELETE SET NULL,
    seller_id          UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    asking_price_cents BIGINT NOT NULL CHECK (asking_price_cents > 0),
    message            TEXT NOT NULL DEFAULT '' CHECK (char_length(message) <= 4000),
    status             TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'contacted', 'won', 'closed')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    handled_by         UUID REFERENCES users (id) ON DELETE SET NULL,
    handled_at         TIMESTAMPTZ
);
CREATE INDEX managed_sale_leads_status_idx ON managed_sale_leads (created_at) WHERE status IN ('new', 'contacted');

ALTER TABLE listings
    ADD COLUMN managed_fee_bps   INTEGER CHECK (managed_fee_bps IS NULL OR managed_fee_bps BETWEEN 0 AND 10000),
    ADD COLUMN broker_id         UUID REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN broker_set_at     TIMESTAMPTZ;

-- The managed-sale threshold, in cents ($250,000).
INSERT INTO platform_settings (key, value) VALUES ('managed_sale_min_cents', '25000000')
ON CONFLICT (key) DO NOTHING;
