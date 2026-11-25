-- Account deletion (anonymised, 14-day grace) and data export (epic 26).

ALTER TABLE users
    -- Set when the owner asks to delete. Cleared by logging in again.
    ADD COLUMN deletion_scheduled_for TIMESTAMPTZ,
    -- Set when the row has been anonymised.
    ADD COLUMN deleted_at             TIMESTAMPTZ;

CREATE INDEX users_deletion_due_idx ON users (deletion_scheduled_for)
    WHERE deletion_scheduled_for IS NOT NULL AND deleted_at IS NULL;

-- One row per export request. The ZIP is kept in blob storage under file_key.
CREATE TABLE data_exports (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued', 'running', 'ready', 'failed', 'expired')),
    file_key     TEXT NOT NULL DEFAULT '',
    size_bytes   BIGINT NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    error        TEXT NOT NULL DEFAULT '' CHECK (char_length(error) <= 500),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at     TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ
);

CREATE INDEX data_exports_queue_idx ON data_exports (requested_at) WHERE status = 'queued';
CREATE INDEX data_exports_user_idx ON data_exports (user_id, requested_at DESC);
