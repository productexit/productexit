-- Email verification. An account must confirm its address before it can act on
-- the market (offer, bid, message, sign an NDA, publish, accept, fund escrow).
ALTER TABLE users ADD COLUMN email_verified_at TIMESTAMPTZ;

-- Accounts that exist today are treated as verified so nobody is locked out.
UPDATE users SET email_verified_at = now();

-- One-time confirmation links. Only the SHA-256 hash of the token is stored.
CREATE TABLE email_verification_tokens (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    email      CITEXT NOT NULL,            -- the address the link confirms
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX email_verification_tokens_user_idx ON email_verification_tokens (user_id, created_at DESC);
