-- Listing detail, seller studio, offers, deals, escrow state and handover.

-- Seller profile line shown on listings ("Full-stack engineer").
ALTER TABLE users ADD COLUMN headline TEXT NOT NULL DEFAULT '' CHECK (char_length(headline) <= 80);

-- Products can be tracked in the Studio before they have users ("building").
ALTER TABLE products DROP CONSTRAINT products_stage_check;
ALTER TABLE products ADD CONSTRAINT products_stage_check
    CHECK (stage IN ('building', 'pre_revenue', 'post_revenue'));
ALTER TABLE products ADD COLUMN runbook TEXT NOT NULL DEFAULT '' CHECK (char_length(runbook) <= 20000);

ALTER TABLE product_metrics
    ADD COLUMN churn_bps INTEGER CHECK (churn_bps BETWEEN 0 AND 10000),
    ADD COLUMN nrr_bps   INTEGER CHECK (nrr_bps BETWEEN 0 AND 100000);

-- Connected data sources (read-only OAuth connections, DNS checks, ...).
CREATE TABLE product_sources (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id        UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    kind              TEXT NOT NULL CHECK (kind IN ('github', 'stripe', 'paddle', 'plausible', 'domain')),
    external_ref      TEXT NOT NULL CHECK (char_length(external_ref) BETWEEN 1 AND 200),
    commit_count      INTEGER CHECK (commit_count >= 0),
    test_coverage_bps INTEGER CHECK (test_coverage_bps BETWEEN 0 AND 10000),
    connected_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_synced_at    TIMESTAMPTZ,
    UNIQUE (product_id, kind)
);

-- Repository language breakdown from the code scan.
CREATE TABLE product_languages (
    product_id UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    name       TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    share_bps  INTEGER NOT NULL CHECK (share_bps BETWEEN 0 AND 10000),
    PRIMARY KEY (product_id, name)
);

-- Third-party accounts that transfer with the product.
CREATE TABLE product_services (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id         UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    layer              TEXT NOT NULL CHECK (char_length(layer) BETWEEN 1 AND 40),
    service            TEXT NOT NULL CHECK (char_length(service) BETWEEN 1 AND 80),
    transfers_as       TEXT NOT NULL DEFAULT '' CHECK (char_length(transfers_as) <= 120),
    monthly_cost_cents BIGINT CHECK (monthly_cost_cents >= 0),
    cost_note          TEXT NOT NULL DEFAULT '' CHECK (char_length(cost_note) <= 40),
    position           SMALLINT NOT NULL DEFAULT 0
);
CREATE INDEX product_services_product_idx ON product_services (product_id, position);

ALTER TABLE listings
    ADD COLUMN sale_reason        TEXT NOT NULL DEFAULT '' CHECK (char_length(sale_reason) <= 4000),
    ADD COLUMN support_days       SMALLINT CHECK (support_days BETWEEN 0 AND 365),
    ADD COLUMN non_compete_months SMALLINT CHECK (non_compete_months BETWEEN 0 AND 60),
    ADD COLUMN price_confirmed_at TIMESTAMPTZ;

-- "What's included in the sale".
CREATE TABLE listing_inclusions (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    listing_id UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    label      TEXT NOT NULL CHECK (char_length(label) BETWEEN 1 AND 120),
    position   SMALLINT NOT NULL DEFAULT 0
);
CREATE INDEX listing_inclusions_listing_idx ON listing_inclusions (listing_id, position);

CREATE TABLE offers (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id   UUID NOT NULL REFERENCES listings (id) ON DELETE RESTRICT,
    buyer_id     UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    currency     CHAR(3) NOT NULL,
    message      TEXT NOT NULL DEFAULT '' CHECK (char_length(message) <= 2000),
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined', 'withdrawn')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at   TIMESTAMPTZ
);
-- One open offer per buyer per listing; withdraw it to make another.
CREATE UNIQUE INDEX offers_one_pending_per_buyer ON offers (listing_id, buyer_id) WHERE status = 'pending';
CREATE INDEX offers_listing_idx ON offers (listing_id, status);
CREATE INDEX offers_buyer_idx ON offers (buyer_id, created_at DESC);

-- A deal is created when the seller accepts an offer. Status transitions
-- happen only in service/deals.go, under SELECT ... FOR UPDATE.
CREATE TABLE deals (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    number                BIGINT GENERATED ALWAYS AS IDENTITY (START WITH 2000) UNIQUE,
    listing_id            UUID NOT NULL REFERENCES listings (id) ON DELETE RESTRICT,
    offer_id              UUID NOT NULL UNIQUE REFERENCES offers (id) ON DELETE RESTRICT,
    buyer_id              UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    seller_id             UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    amount_cents          BIGINT NOT NULL CHECK (amount_cents > 0),
    asking_price_cents    BIGINT NOT NULL CHECK (asking_price_cents > 0),
    currency              CHAR(3) NOT NULL,
    fee_bps               INTEGER NOT NULL CHECK (fee_bps BETWEEN 0 AND 10000),
    inspection_days       SMALLINT NOT NULL CHECK (inspection_days BETWEEN 1 AND 60),
    support_days          SMALLINT NOT NULL DEFAULT 0 CHECK (support_days BETWEEN 0 AND 365),
    status                TEXT NOT NULL DEFAULT 'awaiting_signatures' CHECK (status IN (
                              'awaiting_signatures', 'awaiting_funding', 'handover_in_progress',
                              'inspection', 'completed', 'disputed', 'cancelled', 'refunded')),
    status_before_dispute TEXT,
    agreements_signed_at  TIMESTAMPTZ,
    funded_at             TIMESTAMPTZ,
    inspection_started_at TIMESTAMPTZ,
    completed_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (buyer_id <> seller_id)
);
CREATE UNIQUE INDEX deals_one_active_per_listing ON deals (listing_id)
    WHERE status NOT IN ('cancelled', 'refunded');
CREATE INDEX deals_buyer_idx ON deals (buyer_id);
CREATE INDEX deals_seller_idx ON deals (seller_id);

CREATE TABLE deal_agreements (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    deal_id          UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    kind             TEXT NOT NULL CHECK (kind IN ('asset_purchase', 'ip_assignment', 'transition_services')),
    buyer_signed_at  TIMESTAMPTZ,
    seller_signed_at TIMESTAMPTZ,
    UNIQUE (deal_id, kind)
);

CREATE TABLE handover_items (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id            UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    kind               TEXT NOT NULL CHECK (kind IN (
                           'github_repo', 'domain', 'hosting', 'database', 'payment_processor',
                           'email_list', 'credentials', 'docs', 'social', 'other')),
    code               TEXT NOT NULL CHECK (char_length(code) BETWEEN 1 AND 4),
    title              TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    detail             TEXT NOT NULL DEFAULT '' CHECK (char_length(detail) <= 200),
    position           SMALLINT NOT NULL DEFAULT 0,
    seller_sent_at     TIMESTAMPTZ,
    seller_note        TEXT NOT NULL DEFAULT '' CHECK (char_length(seller_note) <= 500),
    buyer_confirmed_at TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (buyer_confirmed_at IS NULL OR seller_sent_at IS NOT NULL)
);
CREATE INDEX handover_items_deal_idx ON handover_items (deal_id, position);

-- Buyer/seller conversation, kept as dispute evidence.
CREATE TABLE messages (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    deal_id    UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    sender_id  UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    body       TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX messages_deal_idx ON messages (deal_id, created_at DESC);

-- Every deal state change, append-only.
CREATE TABLE deal_events (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    deal_id    UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    actor_id   UUID REFERENCES users (id) ON DELETE SET NULL,
    kind       TEXT NOT NULL,
    data       JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX deal_events_deal_idx ON deal_events (deal_id, created_at DESC);

CREATE TABLE disputes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id     UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    opened_by   UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    reason      TEXT NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 4000),
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX disputes_one_open_per_deal ON disputes (deal_id) WHERE status = 'open';

-- KYC is required to publish once identity verification exists; until then
-- this toggle stays off so sellers can list.
INSERT INTO platform_settings (key, value) VALUES ('publish_requires_kyc', 'false')
ON CONFLICT (key) DO NOTHING;
