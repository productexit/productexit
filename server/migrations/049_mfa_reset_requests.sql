-- Support resets of two-factor (epic 25.4). A request completes only when the
-- account is verified again through a new Stripe Identity session.
CREATE TABLE mfa_reset_requests (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    requested_by        UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    -- The identity session on file when the reset was asked for. Only a different, verified session completes it.
    session_at_request  TEXT NOT NULL DEFAULT '',
    status              TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX mfa_reset_one_pending ON mfa_reset_requests (user_id) WHERE status = 'pending';
