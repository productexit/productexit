-- One-time links that let a person who forgot their password choose a new one.
-- Only the SHA-256 hash of the token is stored; the raw token exists only in
-- the email. A link is dead once used_at is set (or a newer link replaces it).
CREATE TABLE password_reset_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    requested_ip TEXT NOT NULL DEFAULT ''
);

CREATE INDEX password_reset_tokens_user_idx ON password_reset_tokens (user_id) WHERE used_at IS NULL;

INSERT INTO platform_settings (key, value) VALUES ('password_reset_ttl_minutes', '60')
ON CONFLICT (key) DO NOTHING;
