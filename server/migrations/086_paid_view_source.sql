-- Epic 32.B6: listing views from a boost's ad (?src=boost or ?src=paid) count
-- with their own source. They are people, so they count as unique visitors.
-- listing_view_daily.by_source is a JSON object keyed by source, so the rollup
-- needs no change.
ALTER TABLE listing_views DROP CONSTRAINT listing_views_source_check;
ALTER TABLE listing_views ADD CONSTRAINT listing_views_source_check
    CHECK (source IN ('search', 'direct', 'social', 'email_alert', 'internal', 'other', 'ai_agent', 'paid'));
