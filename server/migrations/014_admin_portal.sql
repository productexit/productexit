-- Admin portal: account suspension, runtime integration settings, editable email templates.

-- A suspended account cannot sign in or use the API. The reason is what the
-- person was told; it is shown to them at sign-in and in the email.
ALTER TABLE users
    ADD COLUMN suspended_at      TIMESTAMPTZ,
    ADD COLUMN suspension_reason TEXT NOT NULL DEFAULT '';

CREATE INDEX users_suspended_idx ON users (suspended_at) WHERE suspended_at IS NOT NULL;

-- Third-party credentials set from the admin portal. Each value is encrypted
-- with AES-256-GCM before it is stored. A row overrides the environment
-- variable of the same name; deleting the row falls back to the environment.
CREATE TABLE integration_settings (
    key        TEXT PRIMARY KEY,
    value_enc  BYTEA NOT NULL,
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Overrides for the built-in email templates. The defaults live in code
-- (internal/emailtpl); no row means the default is used.
CREATE TABLE email_templates (
    key        TEXT PRIMARY KEY,
    subject    TEXT NOT NULL,
    body       TEXT NOT NULL,
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
