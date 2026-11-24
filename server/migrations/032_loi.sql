-- Letter of intent and exclusivity. Deals at or above loi_threshold_cents, or on a
-- listing with use_loi, open in status loi and move to due_diligence once both
-- parties sign. Exclusivity pauses other offers instead of declining them.

INSERT INTO platform_settings (key, value) VALUES ('loi_threshold_cents', '5000000');

ALTER TABLE listings ADD COLUMN use_loi BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE offers ADD COLUMN paused_at TIMESTAMPTZ;

-- Freeze expiry while an offer is paused: the expirer skips these rows.
CREATE INDEX offers_paused_idx ON offers (listing_id) WHERE paused_at IS NOT NULL AND status = 'pending';

DO $$
DECLARE cname text;
BEGIN
    FOR cname IN
        SELECT conname FROM pg_constraint con
        WHERE conrelid = 'deals'::regclass AND contype = 'c'
          AND pg_get_constraintdef(con.oid) ILIKE '%awaiting_signatures%'
    LOOP
        EXECUTE format('ALTER TABLE deals DROP CONSTRAINT %I', cname);
    END LOOP;
END $$;

ALTER TABLE deals ADD CONSTRAINT deals_status_check CHECK (status IN (
    'loi', 'due_diligence',
    'awaiting_signatures', 'awaiting_funding', 'handover_in_progress',
    'inspection', 'completed', 'disputed', 'cancelled', 'refunded'));

ALTER TABLE deals
    ADD COLUMN uses_loi BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN payment_structure TEXT NOT NULL DEFAULT 'cash_at_close'
        CHECK (payment_structure IN ('cash_at_close')),
    ADD COLUMN loi_assets TEXT NOT NULL DEFAULT '' CHECK (char_length(loi_assets) <= 8000),
    ADD COLUMN dd_days SMALLINT NOT NULL DEFAULT 21 CHECK (dd_days BETWEEN 7 AND 60),
    ADD COLUMN exclusivity_days SMALLINT NOT NULL DEFAULT 21 CHECK (exclusivity_days BETWEEN 1 AND 60),
    ADD COLUMN target_close DATE,
    ADD COLUMN loi_conditions TEXT NOT NULL DEFAULT '' CHECK (char_length(loi_conditions) <= 2000),
    ADD COLUMN governing_law TEXT NOT NULL DEFAULT '' CHECK (char_length(governing_law) <= 200),
    ADD COLUMN loi_support_days SMALLINT NOT NULL DEFAULT 0 CHECK (loi_support_days BETWEEN 0 AND 365),
    ADD COLUMN loi_buyer_signed_at TIMESTAMPTZ,
    ADD COLUMN loi_seller_signed_at TIMESTAMPTZ,
    ADD COLUMN loi_buyer_signed_name TEXT NOT NULL DEFAULT '' CHECK (char_length(loi_buyer_signed_name) <= 120),
    ADD COLUMN loi_seller_signed_name TEXT NOT NULL DEFAULT '' CHECK (char_length(loi_seller_signed_name) <= 120),
    ADD COLUMN dd_ends_at TIMESTAMPTZ,
    ADD COLUMN exclusivity_ends_at TIMESTAMPTZ,
    ADD COLUMN proceed_requested_at TIMESTAMPTZ,
    ADD COLUMN exclusivity_reminded_3d_at TIMESTAMPTZ,
    ADD COLUMN exclusivity_reminded_at TIMESTAMPTZ;

CREATE INDEX deals_exclusivity_ends_idx ON deals (exclusivity_ends_at)
    WHERE status = 'due_diligence';

DO $$
DECLARE cname text;
BEGIN
    FOR cname IN
        SELECT conname FROM pg_constraint con
        WHERE conrelid = 'deal_agreements'::regclass AND contype = 'c'
          AND pg_get_constraintdef(con.oid) ILIKE '%non_compete_support%'
    LOOP
        EXECUTE format('ALTER TABLE deal_agreements DROP CONSTRAINT %I', cname);
    END LOOP;
    FOR cname IN
        SELECT conname FROM pg_constraint con
        WHERE conrelid = 'deal_agreements'::regclass AND contype = 'c'
          AND pg_get_constraintdef(con.oid) ILIKE '%char_length(body)%'
    LOOP
        EXECUTE format('ALTER TABLE deal_agreements DROP CONSTRAINT %I', cname);
    END LOOP;
END $$;

ALTER TABLE deal_agreements
    ADD CONSTRAINT deal_agreements_kind_check
        CHECK (kind IN ('asset_purchase', 'ip_assignment', 'transition_services', 'non_compete_support', 'loi'));

ALTER TABLE deal_agreements
    ADD CONSTRAINT deal_agreements_body_check CHECK (char_length(body) <= 20000);

-- A proposed exclusivity extension. One unsigned amendment per deal; applied_at
-- freezes it once both parties have signed.
CREATE TABLE loi_amendments (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id              UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    proposed_by          TEXT NOT NULL CHECK (proposed_by IN ('buyer', 'seller')),
    exclusivity_ends_at  TIMESTAMPTZ NOT NULL,
    body                 TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 8000),
    buyer_signed_at      TIMESTAMPTZ,
    seller_signed_at     TIMESTAMPTZ,
    buyer_signed_name    TEXT NOT NULL DEFAULT '' CHECK (char_length(buyer_signed_name) <= 120),
    seller_signed_name   TEXT NOT NULL DEFAULT '' CHECK (char_length(seller_signed_name) <= 120),
    applied_at           TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX loi_amendments_one_open ON loi_amendments (deal_id) WHERE applied_at IS NULL;
