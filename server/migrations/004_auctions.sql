-- Listing formats: fixed price (existing) or auction.
--
-- For both formats listings.asking_price_cents is the list price: the fixed
-- price, or the auction's starting bid. Auctions add a reserve (minimum price,
-- never shown to buyers), a duration and the denormalized bidding state, which
-- is only changed under a row lock on the listing.

ALTER TABLE listings
    ADD COLUMN listing_type        TEXT NOT NULL DEFAULT 'fixed_price' CHECK (listing_type IN ('fixed_price', 'auction')),
    ADD COLUMN reserve_price_cents BIGINT CHECK (reserve_price_cents > 0),
    ADD COLUMN auction_days        SMALLINT CHECK (auction_days BETWEEN 1 AND 60),
    ADD COLUMN ends_at             TIMESTAMPTZ,
    ADD COLUMN current_bid_cents   BIGINT CHECK (current_bid_cents > 0),
    ADD COLUMN bid_count           INTEGER NOT NULL DEFAULT 0 CHECK (bid_count >= 0),
    ADD COLUMN high_bidder_id      UUID REFERENCES users (id) ON DELETE RESTRICT;

ALTER TABLE listings ADD CONSTRAINT listings_auction_complete CHECK (
    listing_type = 'fixed_price' OR status = 'draft'
    OR (reserve_price_cents IS NOT NULL AND auction_days IS NOT NULL AND ends_at IS NOT NULL));
ALTER TABLE listings ADD CONSTRAINT listings_reserve_at_least_start CHECK (
    reserve_price_cents IS NULL OR reserve_price_cents >= asking_price_cents);

-- 'ended': an auction closed without a sale (reserve not met or no bids).
ALTER TABLE listings DROP CONSTRAINT listings_status_check;
ALTER TABLE listings ADD CONSTRAINT listings_status_check
    CHECK (status IN ('draft', 'published', 'under_offer', 'ended', 'sold', 'withdrawn'));

-- An ended auction still blocks a second live listing until the seller
-- accepts the high bid or relists.
DROP INDEX listings_one_active_per_product;
CREATE UNIQUE INDEX listings_one_active_per_product
    ON listings (product_id) WHERE status IN ('draft', 'published', 'under_offer', 'ended');
CREATE INDEX listings_auctions_due_idx ON listings (ends_at)
    WHERE listing_type = 'auction' AND status = 'published';

CREATE TABLE bids (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id   UUID NOT NULL REFERENCES listings (id) ON DELETE RESTRICT,
    bidder_id    UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX bids_listing_idx ON bids (listing_id, amount_cents DESC);
CREATE INDEX bids_bidder_idx ON bids (bidder_id, created_at DESC);

-- A deal comes from an accepted offer or a winning bid, never both.
ALTER TABLE deals ALTER COLUMN offer_id DROP NOT NULL;
ALTER TABLE deals ADD COLUMN bid_id UUID UNIQUE REFERENCES bids (id) ON DELETE RESTRICT;
ALTER TABLE deals ADD CONSTRAINT deals_one_source CHECK (num_nonnulls(offer_id, bid_id) = 1);

-- Auction rules (product rules, so they live here rather than in code or env).
INSERT INTO platform_settings (key, value) VALUES
    ('auction_rules', '{"minIncrementCents": 10000, "minIncrementBps": 200, "extendMinutes": 10, "durationsDays": [3, 5, 7, 10, 14, 30]}')
ON CONFLICT (key) DO NOTHING;
