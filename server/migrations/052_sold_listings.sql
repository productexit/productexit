-- Sold listings and content pages (epic 29).

-- How a completed sale appears on /sold. Anonymous is the default: category,
-- price band and multiple only. A listing whose NDA hides its identity can
-- only be anonymous or hidden (enforced by the service and the public query).
ALTER TABLE deals
    ADD COLUMN sale_visibility             TEXT NOT NULL DEFAULT 'anonymous'
        CHECK (sale_visibility IN ('full', 'anonymous', 'hidden')),
    ADD COLUMN sale_visibility_answered_at TIMESTAMPTZ,
    -- Monthly recurring revenue at completion. Frozen so a later edit to the
    -- listing's figures never changes a past sale's multiple.
    ADD COLUMN sale_mrr_cents              BIGINT CHECK (sale_mrr_cents IS NULL OR sale_mrr_cents >= 0),
    -- Both parties must consent before the sale can be written up as a case study.
    ADD COLUMN case_study_seller_consent_at TIMESTAMPTZ,
    ADD COLUMN case_study_buyer_consent_at  TIMESTAMPTZ;

-- A success story about one completed deal. The timeline is copied from the
-- deal's events when the story is written, so it stays fixed after publication.
CREATE TABLE case_studies (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id       UUID NOT NULL UNIQUE REFERENCES deals (id) ON DELETE RESTRICT,
    headline      TEXT NOT NULL CHECK (char_length(headline) BETWEEN 1 AND 120),
    summary       TEXT NOT NULL DEFAULT '' CHECK (char_length(summary) <= 4000),
    quotes        JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(quotes) = 'array' AND jsonb_array_length(quotes) <= 3),
    timeline      JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(timeline) = 'array'),
    multiple_x100 INTEGER CHECK (multiple_x100 IS NULL OR multiple_x100 >= 0),
    published_at  TIMESTAMPTZ,
    created_by    UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX case_studies_published_idx ON case_studies (published_at DESC) WHERE published_at IS NOT NULL;
