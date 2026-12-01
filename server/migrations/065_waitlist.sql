-- Launch waitlist (F-5): when platform_settings.waitlist_mode is on, the public
-- home and marketplace show a signup panel instead of an empty browse.
CREATE TABLE waitlist_signups (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email      TEXT NOT NULL CHECK (email = lower(email)),
    role       TEXT NOT NULL DEFAULT 'both' CHECK (role IN ('buyer', 'seller', 'both')),
    source     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (email)
);

INSERT INTO platform_settings (key, value) VALUES ('waitlist_mode', 'false')
ON CONFLICT (key) DO NOTHING;
