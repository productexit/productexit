-- Suspension and removal clean-up (docs/runbooks/suspend-fraudulent-seller.md).

-- A bid is voided, never deleted (a deal may reference it): when staff remove a
-- live auction, or when the bidder's account is suspended. Voided bids don't
-- count towards the auction's high bid, bid count or close.
ALTER TABLE bids
    ADD COLUMN voided_at   TIMESTAMPTZ,
    ADD COLUMN void_reason TEXT NOT NULL DEFAULT ''
        CHECK (void_reason IN ('', 'listing_removed', 'bidder_suspended')),
    ADD CONSTRAINT bids_void_reason_set CHECK ((voided_at IS NULL) = (void_reason = ''));

-- Listings that a seller's suspension removed, so reinstatement returns exactly
-- those to draft and leaves listings staff removed for other reasons alone.
ALTER TABLE listings ADD COLUMN suspension_removed_at TIMESTAMPTZ;
CREATE INDEX listings_suspension_removed_idx ON listings (suspension_removed_at) WHERE suspension_removed_at IS NOT NULL;

-- Staff are told about deals a suspension could not stop (past signing, or
-- with the suspended person as buyer): a system flag on the listing.
DO $$
DECLARE cname text;
BEGIN
    SELECT conname INTO cname FROM pg_constraint
     WHERE conrelid = 'listing_flags'::regclass AND contype = 'c'
       AND pg_get_constraintdef(oid) ILIKE '%possible_shill%';
    IF cname IS NULL THEN
        RAISE EXCEPTION 'listing_flags reason check not found';
    END IF;
    EXECUTE format('ALTER TABLE listing_flags DROP CONSTRAINT %I', cname);
END $$;

ALTER TABLE listing_flags ADD CONSTRAINT listing_flags_reason_check CHECK (reason IN (
    'misleading', 'scam', 'prohibited', 'ip', 'other',
    'price_high', 'mrr_mismatch', 'domain_unverified', 'new_seller',
    'possible_shill', 'party_suspended'));
