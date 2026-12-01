-- Growth (epic 31): the weekly digest, buyer–seller matching and the read-only public API.

-- ---- weekly digest --------------------------------------------------------

-- Visitors who asked for the digest. A row receives it only while confirmed and
-- not unsubscribed. The confirmation token is stored as a SHA-256 hash.
CREATE TABLE newsletter_subscribers (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email              TEXT NOT NULL CHECK (email = lower(email)),
    confirmed_at       TIMESTAMPTZ,
    unsubscribed_at    TIMESTAMPTZ,
    source             TEXT NOT NULL DEFAULT '',
    confirm_token_hash TEXT,
    confirm_expires_at TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (email)
);
CREATE UNIQUE INDEX newsletter_subscribers_token_idx ON newsletter_subscribers (confirm_token_hash)
    WHERE confirm_token_hash IS NOT NULL;

-- NULL means "not chosen": the digest is then on for people who act as buyers.
ALTER TABLE users ADD COLUMN notify_digest BOOLEAN;

-- The outbox can address a subscriber who has no account.
ALTER TABLE email_outbox
    ALTER COLUMN user_id DROP NOT NULL,
    ADD COLUMN subscriber_id UUID REFERENCES newsletter_subscribers (id) ON DELETE CASCADE,
    ADD CONSTRAINT email_outbox_one_recipient CHECK ((user_id IS NULL) <> (subscriber_id IS NULL));
CREATE INDEX email_outbox_subscriber_idx ON email_outbox (subscriber_id) WHERE subscriber_id IS NOT NULL;

-- One issue per week (keyed by its Monday), so every instance can try to queue it.
CREATE TABLE newsletter_issues (
    week       DATE PRIMARY KEY,
    covers_to  TIMESTAMPTZ NOT NULL,
    recipients INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO platform_settings (key, value) VALUES
    -- The digest is queued on Monday from this hour (UTC).
    ('digest_hour_utc', '9'),
    -- How many digest emails become due each minute.
    ('digest_batch_per_minute', '100')
ON CONFLICT (key) DO NOTHING;

-- ---- matchmaking ----------------------------------------------------------

ALTER TABLE buyer_profiles ADD COLUMN open_to_invitations BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE listings ADD COLUMN matches_computed_at TIMESTAMPTZ;

-- Buyers a listing suits. Rebuilt from buyer profiles and saved searches; sellers
-- only ever see counts.
CREATE TABLE listing_buyer_matches (
    listing_id   UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    buyer_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    from_profile BOOLEAN NOT NULL DEFAULT false,
    from_search  BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (listing_id, buyer_id)
);
CREATE INDEX listing_buyer_matches_buyer_idx ON listing_buyer_matches (buyer_id);

CREATE TABLE listing_invitations (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id     UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    buyer_id       UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    declined_at    TIMESTAMPTZ,
    decline_reason TEXT CHECK (decline_reason IN
        ('price', 'category', 'revenue', 'tech', 'not_buying', 'other')),
    UNIQUE (listing_id, buyer_id),
    CHECK ((declined_at IS NULL) = (decline_reason IS NULL))
);
CREATE INDEX listing_invitations_buyer_idx ON listing_invitations (buyer_id, created_at DESC);

-- ---- public API -----------------------------------------------------------

-- Keys admins issue to partners. Only the SHA-256 hash of a key is stored.
CREATE TABLE api_keys (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    owner        TEXT NOT NULL CHECK (char_length(owner) BETWEEN 1 AND 200),
    key_hash     TEXT NOT NULL UNIQUE,
    -- The first characters of the key, to tell keys apart.
    key_prefix   TEXT NOT NULL,
    scopes       TEXT[] NOT NULL DEFAULT '{listings:read}',
    -- Requests per hour.
    rate_limit   INT NOT NULL CHECK (rate_limit BETWEEN 1 AND 100000),
    created_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);
