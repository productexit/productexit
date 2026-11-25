-- Two-factor authentication (epic 25).

-- One row per user. The row exists from setup; enabled_at is NULL until the
-- user confirms a code, and login only asks for a code once it is set.
CREATE TABLE user_mfa (
    user_id              UUID PRIMARY KEY REFERENCES users (id) ON DELETE RESTRICT,
    -- Sealed with the integrations settings key (AES-GCM), like other stored secrets.
    totp_secret_enc      TEXT NOT NULL CHECK (char_length(totp_secret_enc) <= 1000),
    enabled_at           TIMESTAMPTZ,
    -- The last 30-second step that was accepted, so a code can't be replayed.
    last_used_step       BIGINT NOT NULL DEFAULT -1,
    -- The last time a second factor was checked. Sensitive actions need it to be recent.
    step_up_at           TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Recovery codes are stored as argon2id hashes. Each works once.
CREATE TABLE mfa_recovery_codes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    code_hash   TEXT NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX mfa_recovery_codes_user_idx ON mfa_recovery_codes (user_id) WHERE used_at IS NULL;

-- Sensitive actions the second factor guards. The threshold is optional: at or
-- above it, a deal needs two-factor even if the rest of the account doesn't.
INSERT INTO platform_settings (key, value) VALUES ('mfa_required_above_cents', '0')
ON CONFLICT (key) DO NOTHING;
