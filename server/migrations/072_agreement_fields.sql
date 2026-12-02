-- L-3 (engineering half): blanks in the deal agreement templates that the
-- parties fill in themselves (legal names, addresses, company details), and the
-- blank check on custom NDA PDFs.

-- One value per blank per deal. The agreement text is re-rendered with these
-- substituted while nothing that uses the blank is signed; signed text is frozen
-- in deal_agreements and signature_records, so a later change never reaches it.
CREATE TABLE deal_agreement_fields (
    deal_id      UUID        NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    key          TEXT        NOT NULL,
    value        TEXT        NOT NULL,
    entered_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    entered_role TEXT        NOT NULL CHECK (entered_role IN ('buyer', 'seller')),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (deal_id, key)
);

-- What the upload check found in a custom NDA: 'unchecked' for files uploaded
-- before this migration, 'clear', 'blanks' (listed in blanks) or 'unreadable'
-- (no text could be extracted, so the seller must check it by eye).
ALTER TABLE nda_documents
    ADD COLUMN blank_check TEXT NOT NULL DEFAULT 'unchecked'
        CHECK (blank_check IN ('unchecked', 'clear', 'blanks', 'unreadable')),
    ADD COLUMN blanks TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN blanks_confirmed_at TIMESTAMPTZ;
