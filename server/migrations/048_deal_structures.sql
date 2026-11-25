-- Deal structures (epic 28): share sales, seller financing, earnouts, and a
-- structured transition plan.

-- 28.1 Sale type. A listing says which it accepts; an offer and its deal carry one.
ALTER TABLE listings
    ADD COLUMN sale_types_accepted TEXT[] NOT NULL DEFAULT '{asset}'
        CHECK (cardinality(sale_types_accepted) > 0 AND sale_types_accepted <@ ARRAY['asset', 'share']::text[]);
ALTER TABLE offers
    ADD COLUMN sale_type TEXT NOT NULL DEFAULT 'asset' CHECK (sale_type IN ('asset', 'share'));
ALTER TABLE deals
    ADD COLUMN sale_type TEXT NOT NULL DEFAULT 'asset' CHECK (sale_type IN ('asset', 'share')),
    -- The part paid through escrow at close. NULL means the whole price (no seller note).
    ADD COLUMN upfront_cents BIGINT CHECK (upfront_cents IS NULL OR upfront_cents > 0);

-- A share sale replaces asset_purchase and ip_assignment with share_purchase.
ALTER TABLE deal_agreements DROP CONSTRAINT deal_agreements_kind_check;
ALTER TABLE deal_agreements ADD CONSTRAINT deal_agreements_kind_check
    CHECK (kind IN ('asset_purchase', 'ip_assignment', 'transition_services', 'non_compete_support', 'loi', 'share_purchase'));

DO $$
DECLARE c record;
BEGIN
    FOR c IN SELECT conname FROM pg_constraint
              WHERE conrelid = 'handover_items'::regclass AND contype = 'c'
                AND pg_get_constraintdef(oid) ILIKE '%github_repo%' LOOP
        EXECUTE format('ALTER TABLE handover_items DROP CONSTRAINT %I', c.conname);
    END LOOP;
END $$;
ALTER TABLE handover_items ADD CONSTRAINT handover_items_kind_check CHECK (kind IN (
    'github_repo', 'domain', 'hosting', 'database', 'payment_processor',
    'email_list', 'credentials', 'docs', 'social', 'other',
    'share_transfer', 'register_update', 'director_resignations'));

-- The seller's disclosure for a share sale. Confirmation of "no undisclosed liabilities" is required.
CREATE TABLE deal_disclosures (
    deal_id                  UUID PRIMARY KEY REFERENCES deals (id) ON DELETE CASCADE,
    jurisdiction             TEXT NOT NULL CHECK (char_length(jurisdiction) BETWEEN 2 AND 80),
    no_undisclosed_liabilities BOOLEAN NOT NULL CHECK (no_undisclosed_liabilities),
    confirmed_by             UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    confirmed_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 28.2 Seller financing. The note is proposed by the buyer and accepted by the seller.
CREATE TABLE seller_notes (
    deal_id         UUID PRIMARY KEY REFERENCES deals (id) ON DELETE CASCADE,
    principal_cents BIGINT NOT NULL CHECK (principal_cents > 0),
    rate_bps        INTEGER NOT NULL CHECK (rate_bps BETWEEN 0 AND 3000),
    term_months     INTEGER NOT NULL CHECK (term_months BETWEEN 1 AND 120),
    frequency       TEXT NOT NULL CHECK (frequency IN ('monthly', 'quarterly')),
    status          TEXT NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'accepted')),
    proposed_by     UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    accepted_by     UUID REFERENCES users (id) ON DELETE RESTRICT,
    accepted_name   TEXT NOT NULL DEFAULT '' CHECK (char_length(accepted_name) <= 120),
    accepted_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'accepted') = (accepted_at IS NOT NULL))
);

-- Each payment is confirmed by both parties. Product Exit does not collect it.
CREATE TABLE deal_installments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id             UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    seq                 INTEGER NOT NULL CHECK (seq > 0),
    due_on              DATE NOT NULL,
    principal_cents     BIGINT NOT NULL CHECK (principal_cents >= 0),
    interest_cents      BIGINT NOT NULL CHECK (interest_cents >= 0),
    buyer_confirmed_at  TIMESTAMPTZ,
    seller_confirmed_at TIMESTAMPTZ,
    paid_at             TIMESTAMPTZ,
    reminded_at         TIMESTAMPTZ,
    UNIQUE (deal_id, seq)
);
CREATE INDEX deal_installments_due_idx ON deal_installments (due_on) WHERE paid_at IS NULL;

-- 28.3 Earnouts. Proposed by the buyer, accepted by the seller.
CREATE TABLE earnouts (
    deal_id          UUID PRIMARY KEY REFERENCES deals (id) ON DELETE CASCADE,
    kind             TEXT NOT NULL CHECK (kind IN ('revenue_share', 'mrr_target')),
    percent_bps      INTEGER CHECK (percent_bps IS NULL OR percent_bps BETWEEN 1 AND 5000),
    target_mrr_cents BIGINT CHECK (target_mrr_cents IS NULL OR target_mrr_cents > 0),
    amount_cents     BIGINT CHECK (amount_cents IS NULL OR amount_cents > 0),
    months           INTEGER NOT NULL CHECK (months BETWEEN 3 AND 36),
    interval_months  INTEGER NOT NULL CHECK (interval_months IN (3, 6)),
    status           TEXT NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'accepted')),
    proposed_by      UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    accepted_at      TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((kind = 'revenue_share') = (percent_bps IS NOT NULL)),
    CHECK ((kind = 'mrr_target') = (target_mrr_cents IS NOT NULL AND amount_cents IS NOT NULL))
);

CREATE TABLE earnout_measurements (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id               UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    seq                   INTEGER NOT NULL CHECK (seq > 0),
    measure_on            DATE NOT NULL,
    status                TEXT NOT NULL DEFAULT 'due' CHECK (status IN ('due', 'measured')),
    mrr_cents             BIGINT,
    trailing_revenue_cents BIGINT,
    achieved              BOOLEAN,
    payment_cents         BIGINT CHECK (payment_cents IS NULL OR payment_cents >= 0),
    measured_at           TIMESTAMPTZ,
    buyer_confirmed_at    TIMESTAMPTZ,
    seller_confirmed_at   TIMESTAMPTZ,
    paid_at               TIMESTAMPTZ,
    reminded_at           TIMESTAMPTZ,
    UNIQUE (deal_id, seq)
);
CREATE INDEX earnout_measurements_due_idx ON earnout_measurements (measure_on) WHERE status = 'due';

-- 28.4 Structured transition support. Replaces the single support_days number for
-- the plan (support_days stays for the existing contract text).
CREATE TABLE transition_plans (
    deal_id        UUID PRIMARY KEY REFERENCES deals (id) ON DELETE CASCADE,
    hours_per_week NUMERIC(4, 1) NOT NULL CHECK (hours_per_week > 0 AND hours_per_week <= 80),
    duration_weeks INTEGER NOT NULL CHECK (duration_weeks BETWEEN 1 AND 104),
    channels       TEXT[] NOT NULL DEFAULT '{}' CHECK (channels <@ ARRAY['email', 'call', 'video', 'chat']::text[]),
    tasks          TEXT[] NOT NULL DEFAULT '{}' CHECK (cardinality(tasks) <= 20),
    updated_by     UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE support_sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id            UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    logged_by          UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    hours              NUMERIC(4, 2) NOT NULL CHECK (hours > 0 AND hours <= 24),
    session_on         DATE NOT NULL,
    notes              TEXT NOT NULL DEFAULT '' CHECK (char_length(notes) <= 1000),
    buyer_confirmed_at TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX support_sessions_deal_idx ON support_sessions (deal_id, session_on);

-- The payment structure now has a second value.
ALTER TABLE deals DROP CONSTRAINT deals_payment_structure_check;
ALTER TABLE deals ADD CONSTRAINT deals_payment_structure_check
    CHECK (payment_structure IN ('cash_at_close', 'seller_note'));
