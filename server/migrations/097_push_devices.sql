-- Push notifications to the iPhone app (APNs). One row per device token; a
-- token belongs to one account at a time, and registering it from another
-- account moves it there. disabled_at is set when APNs says the token is gone.
CREATE TABLE push_devices (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token        TEXT NOT NULL UNIQUE,
    environment  TEXT NOT NULL CHECK (environment IN ('sandbox', 'production')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    disabled_at  TIMESTAMPTZ
);
CREATE INDEX push_devices_user_idx ON push_devices (user_id) WHERE disabled_at IS NULL;

-- The sender pushes only to accounts with a live session; this keeps that
-- check to the user's unrevoked tokens.
CREATE INDEX refresh_tokens_live_user_idx ON refresh_tokens (user_id) WHERE revoked_at IS NULL;

-- When the push sender handled a notification (sent, or decided not to).
-- Everything already in the notification centre counts as handled, so turning
-- push on never sends old news.
ALTER TABLE notifications ADD COLUMN pushed_at TIMESTAMPTZ;
UPDATE notifications SET pushed_at = now();
CREATE INDEX notifications_unpushed_idx ON notifications (created_at) WHERE pushed_at IS NULL;
