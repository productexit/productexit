-- Watchlist, saved searches and their alerts.

ALTER TABLE users
    ADD COLUMN notify_watchlist BOOLEAN NOT NULL DEFAULT TRUE,
    -- Digests go out at 09:00 here. An IANA zone name.
    ADD COLUMN timezone TEXT NOT NULL DEFAULT 'UTC';

CREATE TABLE watchlist (
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    listing_id UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, listing_id)
);
CREATE INDEX watchlist_listing_idx ON watchlist (listing_id);

-- One row per thing that happened to a watched listing. The unique key makes
-- each event happen once per watcher; emails_at stays NULL until the event
-- has been put into an email (at most one watchlist email per user per hour).
CREATE TABLE watch_events (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    listing_id UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('price_drop', 'auction_started', 'auction_24h', 'auction_1h',
                                             'under_offer', 'sold', 'published', 'new_metrics')),
    detail     TEXT NOT NULL DEFAULT '',
    event_key  TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    emailed_at TIMESTAMPTZ,
    UNIQUE (user_id, event_key)
);
CREATE INDEX watch_events_unsent_idx ON watch_events (user_id) WHERE emailed_at IS NULL;

CREATE TABLE saved_searches (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name            TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    -- The marketplace's own query parameters: q, category, billingModel, stage,
    -- listingType, techStack, minPriceCents, maxPriceCents, revenueVerified, codeScanPassed.
    query           JSONB NOT NULL DEFAULT '{}'::jsonb,
    alert_frequency TEXT NOT NULL DEFAULT 'daily' CHECK (alert_frequency IN ('instant', 'daily', 'weekly', 'off')),
    last_alerted_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX saved_searches_user_idx ON saved_searches (user_id, created_at DESC);
CREATE INDEX saved_searches_alerting_idx ON saved_searches (alert_frequency) WHERE alert_frequency <> 'off';

-- A listing alerts a person once, however many of their searches it matches.
CREATE TABLE saved_search_hits (
    saved_search_id UUID NOT NULL REFERENCES saved_searches (id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    listing_id      UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    alerted_at      TIMESTAMPTZ,
    PRIMARY KEY (saved_search_id, listing_id),
    UNIQUE (user_id, listing_id)
);
CREATE INDEX saved_search_hits_unsent_idx ON saved_search_hits (user_id) WHERE alerted_at IS NULL;
