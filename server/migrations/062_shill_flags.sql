-- Shill-bid and collusion signals reuse listing_flags. A bid or offer from an
-- account that shares a signup signal with the seller is allowed and flagged
-- for staff (possible_shill) instead of being refused.

DO $$
DECLARE cname text;
BEGIN
    SELECT conname INTO cname FROM pg_constraint
     WHERE conrelid = 'listing_flags'::regclass AND contype = 'c'
       AND pg_get_constraintdef(oid) ILIKE '%price_high%';
    IF cname IS NULL THEN
        RAISE EXCEPTION 'listing_flags reason check not found';
    END IF;
    EXECUTE format('ALTER TABLE listing_flags DROP CONSTRAINT %I', cname);
END $$;

ALTER TABLE listing_flags ADD CONSTRAINT listing_flags_reason_check CHECK (reason IN (
    'misleading', 'scam', 'prohibited', 'ip', 'other',
    'price_high', 'mrr_mismatch', 'domain_unverified', 'new_seller',
    'possible_shill'));
