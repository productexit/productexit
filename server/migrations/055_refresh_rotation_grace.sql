-- Reuse grace for rotated refresh tokens. Two tabs, or a retry after a lost
-- response, can present the same token twice within a few seconds.
ALTER TABLE refresh_tokens
    -- The token that rotation issued in place of this one. NULL for a token that
    -- is live, or was revoked for any other reason before it was ever rotated.
    ADD COLUMN replaced_by UUID REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    -- Random input from which the successor is re-derived, given the raw token
    -- being presented. Cleared as soon as the grace no longer applies.
    ADD COLUMN grace_nonce BYTEA,
    -- How many times this token has been accepted again after rotation.
    ADD COLUMN grace_uses  INTEGER NOT NULL DEFAULT 0;

CREATE INDEX refresh_tokens_replaced_by_idx ON refresh_tokens (replaced_by) WHERE replaced_by IS NOT NULL;
