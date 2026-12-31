-- Emails can be laid out in blocks. NULL means the layout follows from the
-- text in body. With blocks, body holds the text version made from them, so a
-- release that doesn't know this column still sends the right words.
ALTER TABLE email_templates ADD COLUMN blocks JSONB;

-- The look every email shares. No row means the built-in one
-- (emailtpl.DefaultDesign).
CREATE TABLE email_design (
    id         BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    design     JSONB NOT NULL,
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
