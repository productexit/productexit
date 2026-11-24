-- Listing moderation: take-down and restore, a pre-publication review queue,
-- and flags (reports from users, automated signals) for staff to work through.

ALTER TABLE listings DROP CONSTRAINT listings_status_check;
ALTER TABLE listings ADD CONSTRAINT listings_status_check CHECK (status IN (
    'draft', 'pending_review', 'published', 'under_offer', 'ended', 'sold', 'withdrawn', 'removed'));

-- A listing in review has not been published yet; a removed draft never was.
ALTER TABLE listings DROP CONSTRAINT listings_check;
ALTER TABLE listings ADD CONSTRAINT listings_published_at_check CHECK (
    status IN ('draft', 'pending_review', 'removed') OR published_at IS NOT NULL);

-- An auction's clock starts when it is approved, so a listing in review has no end yet.
ALTER TABLE listings DROP CONSTRAINT listings_auction_complete;
ALTER TABLE listings ADD CONSTRAINT listings_auction_complete CHECK (
    listing_type = 'fixed_price' OR status IN ('draft', 'pending_review', 'removed')
    OR (reserve_price_cents IS NOT NULL AND auction_days IS NOT NULL AND ends_at IS NOT NULL));

-- Both new states still hold the product's single live slot: a removed listing
-- blocks a new one until staff restore it.
DROP INDEX listings_one_active_per_product;
CREATE UNIQUE INDEX listings_one_active_per_product
    ON listings (product_id) WHERE status IN ('draft', 'pending_review', 'published', 'under_offer', 'ended', 'removed');

ALTER TABLE listings
    ADD COLUMN removed_at        TIMESTAMPTZ,
    ADD COLUMN removal_reason    TEXT NOT NULL DEFAULT '' CHECK (char_length(removal_reason) <= 2000),
    ADD COLUMN removed_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    -- What a reviewer asked the seller to change before the listing can go live.
    ADD COLUMN review_note       TEXT NOT NULL DEFAULT '' CHECK (char_length(review_note) <= 2000),
    ADD COLUMN submitted_at      TIMESTAMPTZ;

CREATE INDEX listings_pending_review_idx ON listings (submitted_at) WHERE status = 'pending_review';

CREATE TABLE listing_flags (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id  UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    source      TEXT NOT NULL CHECK (source IN ('user', 'system')),
    reason      TEXT NOT NULL CHECK (reason IN (
                    'misleading', 'scam', 'prohibited', 'ip', 'other',
                    'price_high', 'mrr_mismatch', 'domain_unverified', 'new_seller')),
    detail      TEXT NOT NULL DEFAULT '' CHECK (char_length(detail) <= 2000),
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'dismissed', 'actioned')),
    created_by  UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_by UUID REFERENCES users (id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ,
    resolution_note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX listing_flags_listing_idx ON listing_flags (listing_id, status);
CREATE INDEX listing_flags_open_idx ON listing_flags (created_at) WHERE status = 'open';
-- One report per user per listing.
CREATE UNIQUE INDEX listing_flags_one_report_per_user ON listing_flags (listing_id, created_by) WHERE source = 'user';
-- Publishing again doesn't stack the same automated flag.
CREATE UNIQUE INDEX listing_flags_one_open_system ON listing_flags (listing_id, reason) WHERE source = 'system' AND status = 'open';

INSERT INTO platform_settings (key, value) VALUES
    ('listing_review_mode', '"off"'),
    ('moderation_rules', '{"maxPriceToAnnualRevenue": 10, "mrrMismatchPercent": 20, "newSellerDays": 7}')
ON CONFLICT (key) DO NOTHING;
