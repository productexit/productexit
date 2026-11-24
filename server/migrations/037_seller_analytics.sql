-- Seller listing analytics: anonymous view counts, rolled up daily, plus the
-- weekly seller report preference.

-- One row per visitor per listing per day. visitor_hash is
-- SHA-256(daily-rotating salt | IP | user agent), so a raw address is never
-- stored and the same person can't be followed from one day to the next.
-- Rows older than 30 days are deleted once they've been rolled up.
CREATE TABLE listing_views (
    listing_id   UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    day          DATE NOT NULL,
    visitor_hash BYTEA NOT NULL,
    source       TEXT NOT NULL CHECK (source IN ('search', 'direct', 'social', 'email_alert', 'internal', 'other')),
    views        INTEGER NOT NULL DEFAULT 1 CHECK (views > 0),
    PRIMARY KEY (listing_id, day, visitor_hash)
);
CREATE INDEX listing_views_day_idx ON listing_views (day);

-- Daily totals kept after the raw rows are deleted.
CREATE TABLE listing_view_daily (
    listing_id      UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    day             DATE NOT NULL,
    views           INTEGER NOT NULL,
    unique_visitors INTEGER NOT NULL,
    by_source       JSONB NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (listing_id, day)
);

-- The Monday report for published listings.
ALTER TABLE users ADD COLUMN notify_reports BOOLEAN NOT NULL DEFAULT TRUE;
