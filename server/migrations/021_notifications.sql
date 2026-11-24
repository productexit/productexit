-- Transactional notifications: an email outbox written in the same transaction
-- as the event that causes it, an in-app notification centre, and the two new
-- email preferences (messages, product updates).

ALTER TABLE users
    ADD COLUMN notify_messages  BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN notify_marketing BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE email_outbox (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    template_key TEXT NOT NULL,
    data         JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- One row per event, e.g. offer_received:<offerId>: re-running a service never sends twice.
    dedupe_key   TEXT NOT NULL UNIQUE,
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'skipped')),
    attempts     INT NOT NULL DEFAULT 0,
    last_error   TEXT NOT NULL DEFAULT '',
    send_after   TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX email_outbox_due_idx ON email_outbox (send_after) WHERE status = 'pending';
CREATE INDEX email_outbox_recent_idx ON email_outbox (created_at DESC);
CREATE INDEX email_outbox_template_idx ON email_outbox (template_key, created_at DESC);

CREATE TABLE notifications (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    link       TEXT NOT NULL DEFAULT '',
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC, id DESC);
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;
CREATE INDEX notifications_created_idx ON notifications (created_at);
