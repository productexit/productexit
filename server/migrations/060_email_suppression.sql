-- Email bounce and complaint suppression (launch-readiness F-8).
--
-- The launch note called the user column email_bouncing_at. This migration uses
-- email_suppressed_at plus email_suppressed_reason so a spam complaint stops
-- mail the same way a hard bounce does:
--   email_suppressed_at      set  <=>  the address is suppressed
--   email_suppressed_reason  hard_bounce | complaint
-- Soft bounces do not set either column.
--
-- newsletter_subscribers gets the same pair. A suppressed subscriber is not
-- unsubscribed: clearing the suppression lets a still-subscribed address
-- receive the digest again.
--
-- email_suppression_events is the webhook log. It stores a SHA-256 of the
-- lowercased address, never the address itself, and is the idempotency key
-- for a provider delivery.

ALTER TABLE users
    ADD COLUMN email_suppressed_at TIMESTAMPTZ,
    ADD COLUMN email_suppressed_reason TEXT,
    ADD CONSTRAINT users_email_suppression_chk CHECK (
        (email_suppressed_at IS NULL AND email_suppressed_reason IS NULL)
        OR (email_suppressed_at IS NOT NULL AND email_suppressed_reason IN ('hard_bounce', 'complaint'))
    );

ALTER TABLE newsletter_subscribers
    ADD COLUMN suppressed_at TIMESTAMPTZ,
    ADD COLUMN suppressed_reason TEXT,
    ADD CONSTRAINT newsletter_subscribers_suppression_chk CHECK (
        (suppressed_at IS NULL AND suppressed_reason IS NULL)
        OR (suppressed_at IS NOT NULL AND suppressed_reason IN ('hard_bounce', 'complaint'))
    );

CREATE TABLE email_suppression_events (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_hash TEXT NOT NULL CHECK (email_hash ~ '^[0-9a-f]{64}$'),
    reason     TEXT NOT NULL CHECK (reason IN ('hard_bounce', 'complaint')),
    provider   TEXT NOT NULL CHECK (provider IN ('resend')),
    event_id   TEXT NOT NULL CHECK (char_length(event_id) BETWEEN 1 AND 200),
    summary    TEXT NOT NULL DEFAULT '' CHECK (char_length(summary) <= 300),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, event_id, email_hash)
);

CREATE INDEX email_suppression_events_hash_idx
    ON email_suppression_events (email_hash, created_at DESC);
