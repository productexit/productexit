-- The non-compete and post-sale support terms are a contract.
-- The seller signs them on the listing. When a deal opens, those terms are
-- frozen into an agreement both parties sign by typing their name.

ALTER TABLE listings
    ADD COLUMN handover_signed_at   TIMESTAMPTZ,
    ADD COLUMN handover_signed_name TEXT NOT NULL DEFAULT '' CHECK (char_length(handover_signed_name) <= 120);

ALTER TABLE deals
    ADD COLUMN non_compete_months SMALLINT NOT NULL DEFAULT 0 CHECK (non_compete_months BETWEEN 0 AND 60);

-- Replace the kind check so the handover contract can be stored with the others.
DO $$
DECLARE
    cname text;
BEGIN
    SELECT con.conname INTO cname
    FROM pg_constraint con
    WHERE con.conrelid = 'deal_agreements'::regclass
      AND con.contype = 'c'
      AND pg_get_constraintdef(con.oid) ILIKE '%kind%';
    IF cname IS NOT NULL THEN
        EXECUTE format('ALTER TABLE deal_agreements DROP CONSTRAINT %I', cname);
    END IF;
END $$;

ALTER TABLE deal_agreements
    ADD CONSTRAINT deal_agreements_kind_check
        CHECK (kind IN ('asset_purchase', 'ip_assignment', 'transition_services', 'non_compete_support'));

ALTER TABLE deal_agreements
    ADD COLUMN body               TEXT NOT NULL DEFAULT '' CHECK (char_length(body) <= 12000),
    ADD COLUMN buyer_signed_name  TEXT NOT NULL DEFAULT '' CHECK (char_length(buyer_signed_name) <= 120),
    ADD COLUMN seller_signed_name TEXT NOT NULL DEFAULT '' CHECK (char_length(seller_signed_name) <= 120);
