-- AI agents that fetch a listing for a person or for a search answer
-- (ChatGPT-User, Claude-User, Perplexity, ...) count as views with their own
-- source. Unique visitors, the funnel and the benchmarks stay people only.
ALTER TABLE listing_views DROP CONSTRAINT listing_views_source_check;
ALTER TABLE listing_views ADD CONSTRAINT listing_views_source_check
    CHECK (source IN ('search', 'direct', 'social', 'email_alert', 'internal', 'other', 'ai_agent'));
