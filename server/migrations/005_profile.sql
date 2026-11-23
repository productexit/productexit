-- Profile details and Checkr background-check state. The API never stores a
-- Social Security number; Checkr's hosted invitation collects that.

ALTER TABLE users
    ADD COLUMN first_name TEXT NOT NULL DEFAULT '' CHECK (char_length(first_name) <= 80),
    ADD COLUMN last_name TEXT NOT NULL DEFAULT '' CHECK (char_length(last_name) <= 80),
    ADD COLUMN about TEXT NOT NULL DEFAULT '' CHECK (char_length(about) <= 2000),
    ADD COLUMN expertise TEXT[] NOT NULL DEFAULT '{}' CHECK (cardinality(expertise) <= 12),
    ADD COLUMN avatar_file TEXT NOT NULL DEFAULT '',
    ADD COLUMN background_check_status TEXT NOT NULL DEFAULT 'none'
        CHECK (background_check_status IN ('none', 'pending', 'clear', 'consider', 'suspended', 'expired', 'canceled')),
    ADD COLUMN checkr_candidate_id TEXT,
    ADD COLUMN checkr_invitation_id TEXT,
    ADD COLUMN checkr_invitation_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN checkr_invitation_expires_at TIMESTAMPTZ,
    ADD COLUMN checkr_report_id TEXT;

CREATE UNIQUE INDEX users_checkr_candidate_id_idx
    ON users (checkr_candidate_id)
    WHERE checkr_candidate_id IS NOT NULL;
