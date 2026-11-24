-- Counter-offers: an offer thread is a chain of offers between one buyer and
-- the seller. Exactly one row of a thread is pending; the party who did not
-- propose it can accept, decline or counter it.

ALTER TABLE offers DROP CONSTRAINT offers_status_check;
ALTER TABLE offers ADD CONSTRAINT offers_status_check
    CHECK (status IN ('pending', 'accepted', 'declined', 'withdrawn', 'countered', 'expired'));

ALTER TABLE offers
    ADD COLUMN thread_id       UUID,
    ADD COLUMN parent_offer_id UUID REFERENCES offers (id) ON DELETE SET NULL,
    -- buyer_id stays the buyer on every row; this says who made this proposal.
    ADD COLUMN proposed_by     TEXT NOT NULL DEFAULT 'buyer' CHECK (proposed_by IN ('buyer', 'seller')),
    ADD COLUMN expires_at      TIMESTAMPTZ,
    ADD COLUMN inspection_days SMALLINT CHECK (inspection_days BETWEEN 1 AND 60),
    ADD COLUMN support_days    SMALLINT CHECK (support_days BETWEEN 0 AND 365),
    ADD COLUMN terms_note      TEXT NOT NULL DEFAULT '' CHECK (char_length(terms_note) <= 2000);

UPDATE offers SET thread_id = id;
ALTER TABLE offers ALTER COLUMN thread_id SET NOT NULL;
CREATE INDEX offers_thread_idx ON offers (thread_id, created_at);
CREATE INDEX offers_parent_idx ON offers (parent_offer_id);

-- Open offers made before this migration get the default window from now.
UPDATE offers SET expires_at = now() + interval '7 days' WHERE status = 'pending';
CREATE INDEX offers_expiry_idx ON offers (expires_at) WHERE status = 'pending';
-- offers_one_pending_per_buyer (listing, buyer) WHERE status = 'pending' is unchanged:
-- it still allows one open row per thread, since a thread has one buyer.

INSERT INTO platform_settings (key, value) VALUES
    ('offer_max_rounds', '10'),
    ('offer_default_expiry_days', '7')
ON CONFLICT (key) DO NOTHING;
