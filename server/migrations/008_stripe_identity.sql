-- Stripe Identity verification. kyc_status (from 001) is the result; these
-- columns track the session. The hosted URL is single-use and is never
-- stored, and neither are Stripe's verified outputs (name, DOB, ID number).

ALTER TABLE users
    ADD COLUMN stripe_identity_session_id TEXT,
    ADD COLUMN identity_error_code TEXT NOT NULL DEFAULT '' CHECK (char_length(identity_error_code) <= 80),
    ADD COLUMN identity_verified_at TIMESTAMPTZ;

CREATE UNIQUE INDEX users_stripe_identity_session_id_idx
    ON users (stripe_identity_session_id)
    WHERE stripe_identity_session_id IS NOT NULL;
