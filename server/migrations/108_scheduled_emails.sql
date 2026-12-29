-- Weekly digests and seller reports that an admin queued for a set time
-- (WeeklyEmailService). The emails are built when the time comes, so they hold
-- that moment's listings and recipients.
CREATE TABLE scheduled_emails (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind        TEXT NOT NULL CHECK (kind IN ('weekly_digest', 'listing_weekly_report')),
    send_at     TIMESTAMPTZ NOT NULL,
    status      TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'sent', 'missed', 'cancelled')),
    recipients  INT NOT NULL DEFAULT 0,
    -- Why nothing, or not everything, was sent.
    note        TEXT NOT NULL DEFAULT '',
    created_by  UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

-- One a day of each kind: a second would find nothing new to send.
CREATE UNIQUE INDEX scheduled_emails_one_a_day_idx
    ON scheduled_emails (kind, ((send_at AT TIME ZONE 'UTC')::date)) WHERE status = 'scheduled';
CREATE INDEX scheduled_emails_due_idx ON scheduled_emails (send_at) WHERE status = 'scheduled';

-- The weekly times are now a day and an hour (0 is Sunday). The digest keeps
-- the hour it had, in UTC; reports go by each seller's own time zone.
INSERT INTO platform_settings (key, value) VALUES
    ('weekly_digest_schedule', jsonb_build_object('enabled', true, 'weekday', 1, 'hour', COALESCE(
        (SELECT CASE WHEN value::text ~ '^([0-9]|1[0-9]|2[0-3])$' THEN value::text::int END
         FROM platform_settings WHERE key = 'digest_hour_utc'), 9))),
    ('listing_weekly_report_schedule', '{"enabled": true, "weekday": 1, "hour": 9}')
ON CONFLICT (key) DO NOTHING;
DELETE FROM platform_settings WHERE key = 'digest_hour_utc';
