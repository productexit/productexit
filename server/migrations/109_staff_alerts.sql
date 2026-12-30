-- Push alerts to staff in the admin iPhone app: signups, new listings, flags
-- and money (service/staff_alerts.go).

-- Which app a device token belongs to: each has its own APNs topic, and staff
-- alerts and marketplace notifications never reach the other one.
ALTER TABLE push_devices ADD COLUMN app TEXT NOT NULL DEFAULT 'marketplace'
    CHECK (app IN ('marketplace', 'admin'));

-- What each member of staff wants to hear about. No row means everything.
CREATE TABLE staff_alert_settings (
    user_id  UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    signups  BOOLEAN NOT NULL DEFAULT true,
    listings BOOLEAN NOT NULL DEFAULT true,
    flags    BOOLEAN NOT NULL DEFAULT true,
    revenue  BOOLEAN NOT NULL DEFAULT true
);

-- Alerts waiting to be pushed, one row per recipient, written in the
-- transaction of the event. The sender deletes a row as it takes it.
CREATE TABLE staff_alerts (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('signup', 'listing', 'flag', 'revenue')),
    title      TEXT NOT NULL,
    link       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX staff_alerts_created_idx ON staff_alerts (created_at);
CREATE INDEX staff_alerts_user_idx ON staff_alerts (user_id);
