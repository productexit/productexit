-- Staff handling of disputes (resolution, notes to the parties) and of
-- reported inquiry messages (soft-removal, one decision per message).

ALTER TABLE disputes
    ADD COLUMN resolved_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN outcome         TEXT CHECK (outcome IN ('resume', 'cancel', 'refer_to_escrow')),
    ADD COLUMN resolution_note TEXT NOT NULL DEFAULT '' CHECK (char_length(resolution_note) <= 4000);
CREATE INDEX disputes_status_idx ON disputes (status, created_at);

-- Staff talk to the parties inside the deal record. Internal notes never leave staff.
CREATE TABLE dispute_notes (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    dispute_id UUID NOT NULL REFERENCES disputes (id) ON DELETE CASCADE,
    deal_id    UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    author_id  UUID REFERENCES users (id) ON DELETE SET NULL,
    body       TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4000),
    visibility TEXT NOT NULL CHECK (visibility IN ('internal', 'parties')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX dispute_notes_dispute_idx ON dispute_notes (dispute_id, created_at);
CREATE INDEX dispute_notes_deal_idx ON dispute_notes (deal_id, created_at) WHERE visibility = 'parties';

-- Removed by staff: the body is shown as "Removed by Sellbility" to both
-- parties and kept here for the record.
ALTER TABLE conversation_messages
    ADD COLUMN removed_at TIMESTAMPTZ,
    ADD COLUMN removed_by UUID REFERENCES users (id) ON DELETE SET NULL;

ALTER TABLE message_reports
    ADD COLUMN resolved_by UUID REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN resolved_at TIMESTAMPTZ,
    ADD COLUMN action      TEXT CHECK (action IN ('dismiss', 'remove_message', 'suspend_sender'));
