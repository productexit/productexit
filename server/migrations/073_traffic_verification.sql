-- Verified traffic (F-12): a seller links Plausible with a read-only Stats API
-- key for a site on their verified domain. The importer stores monthly visitors
-- and pageviews here and marks a 'traffic' verification passed.

-- Add 'traffic' to the verification kinds, keeping any kind another migration
-- has added to the list.
DO $$
DECLARE def TEXT;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO def FROM pg_constraint
     WHERE conrelid = 'product_verifications'::regclass AND conname = 'product_verifications_kind_check';
    IF def IS NULL THEN
        ALTER TABLE product_verifications ADD CONSTRAINT product_verifications_kind_check
            CHECK (kind IN ('revenue', 'code_scan', 'domain', 'traffic'));
    ELSIF def NOT LIKE '%''traffic''%' THEN
        ALTER TABLE product_verifications DROP CONSTRAINT product_verifications_kind_check;
        EXECUTE 'ALTER TABLE product_verifications ADD CONSTRAINT product_verifications_kind_check '
            || regexp_replace(def, '\]\)', ', ''traffic''::text])');
    END IF;
END $$;

CREATE TABLE product_traffic (
    product_id             UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    period                 DATE NOT NULL CHECK (extract(day FROM period) = 1),
    source                 TEXT NOT NULL CHECK (source IN ('plausible')),
    visitors               BIGINT NOT NULL CHECK (visitors >= 0),
    pageviews              BIGINT NOT NULL CHECK (pageviews >= 0),
    -- Set when the source was disconnected: the month stays, no longer verified.
    source_disconnected_at TIMESTAMPTZ,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, period, source)
);

-- One Plausible site backs one product at a time. Demo rows without a key don't count.
CREATE UNIQUE INDEX product_sources_traffic_site_uidx
    ON product_sources (lower(external_ref))
    WHERE kind = 'plausible' AND disconnected_at IS NULL AND access_token_enc IS NOT NULL;

CREATE INDEX product_sources_traffic_due_idx
    ON product_sources (next_sync_at)
    WHERE disconnected_at IS NULL AND kind = 'plausible';
