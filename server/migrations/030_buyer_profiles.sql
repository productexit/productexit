-- Buyer profiles and proof of funds. A buyer describes what they buy; a
-- statement they upload is reviewed by an admin and reduced to a tier.
-- Sellers can require a verified identity and a tier that covers the price.

CREATE TABLE buyer_profiles (
    user_id                          UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    buyer_type                       TEXT NOT NULL CHECK (buyer_type IN ('individual', 'company', 'fund', 'search_fund')),
    company_name                     TEXT NOT NULL DEFAULT '',
    about                            TEXT NOT NULL DEFAULT '',
    budget_min_cents                 BIGINT CHECK (budget_min_cents IS NULL OR budget_min_cents >= 0),
    budget_max_cents                 BIGINT CHECK (budget_max_cents IS NULL OR budget_max_cents >= 0),
    currency                         CHAR(3) NOT NULL DEFAULT 'USD',
    categories                       TEXT[] NOT NULL DEFAULT '{}',
    business_models                  TEXT[] NOT NULL DEFAULT '{}',
    min_mrr_cents                    BIGINT CHECK (min_mrr_cents IS NULL OR min_mrr_cents >= 0),
    max_mrr_cents                    BIGINT CHECK (max_mrr_cents IS NULL OR max_mrr_cents >= 0),
    acquisitions_count_self_reported INT CHECK (acquisitions_count_self_reported IS NULL OR acquisitions_count_self_reported >= 0),
    linkedin_url                     TEXT NOT NULL DEFAULT '',
    website_url                      TEXT NOT NULL DEFAULT '',
    updated_at                       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (budget_min_cents IS NULL OR budget_max_cents IS NULL OR budget_min_cents <= budget_max_cents),
    CHECK (min_mrr_cents IS NULL OR max_mrr_cents IS NULL OR min_mrr_cents <= max_mrr_cents)
);

-- Statements. The file is deleted 30 days after review; the verdict stays.
CREATE TABLE proof_documents (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    data         BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- method 'plaid' is reserved: a later change reads a balance once and stores
-- only the tier. Nothing here calls Plaid.
CREATE TABLE proof_of_funds (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    method           TEXT NOT NULL CHECK (method IN ('document', 'plaid')),
    tier             TEXT CHECK (tier IS NULL OR tier IN ('under_50k', '50k_250k', '250k_1m', '1m_plus')),
    status           TEXT NOT NULL CHECK (status IN ('pending', 'verified', 'rejected', 'expired')),
    document_id      UUID REFERENCES proof_documents (id) ON DELETE SET NULL,
    reviewed_by      UUID REFERENCES users (id),
    reviewed_at      TIMESTAMPTZ,
    rejection_reason TEXT NOT NULL DEFAULT '',
    expires_at       TIMESTAMPTZ,
    -- When the 7-day warning was queued, so a second instance does not send it again.
    expiry_notice_at TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status <> 'verified' OR (tier IS NOT NULL AND expires_at IS NOT NULL))
);

-- One statement in review per buyer. Older verdicts stay as history.
CREATE UNIQUE INDEX proof_of_funds_one_pending ON proof_of_funds (user_id) WHERE status = 'pending';
CREATE INDEX proof_of_funds_user_idx ON proof_of_funds (user_id, created_at DESC);
CREATE INDEX proof_of_funds_pending_idx ON proof_of_funds (created_at) WHERE status = 'pending';
CREATE INDEX proof_of_funds_expiry_idx ON proof_of_funds (expires_at) WHERE status = 'verified';

ALTER TABLE listings
    ADD COLUMN require_verified_identity BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN require_proof_of_funds BOOLEAN NOT NULL DEFAULT false;
