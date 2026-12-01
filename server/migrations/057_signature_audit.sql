-- Audit trail for electronic signatures (launch-readiness L-3).
--
-- One row per signer per document signed: who, when, from where, which consent
-- to electronic records they gave, and the exact text signed with its hash.
-- The existing name and time columns stay the record of whether something is
-- signed. Signatures made before this migration have no row here.
CREATE TABLE signature_records (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subject          TEXT NOT NULL CHECK (subject IN (
                         'deal_agreement', 'loi_amendment', 'nda', 'seller_note', 'earnout', 'handover_contract')),
    deal_id          UUID REFERENCES deals (id) ON DELETE CASCADE,
    agreement_kind   TEXT NOT NULL DEFAULT '', -- deal_agreements.kind, including 'loi'
    amendment_id     UUID,                     -- no foreign key: a replaced amendment is deleted, its record is kept
    nda_signature_id UUID REFERENCES nda_signatures (id) ON DELETE CASCADE,
    listing_id       UUID REFERENCES listings (id) ON DELETE CASCADE,
    signer_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    signer_role      TEXT NOT NULL CHECK (signer_role IN ('buyer', 'seller')),
    signed_name      TEXT NOT NULL CHECK (char_length(signed_name) BETWEEN 1 AND 120),
    signed_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    ip               TEXT NOT NULL DEFAULT '',
    user_agent       TEXT NOT NULL DEFAULT '',
    consent_version  TEXT NOT NULL CHECK (consent_version <> ''),
    document_text    TEXT NOT NULL CHECK (document_text <> ''),
    -- SHA-256 of document_text, or of the seller's NDA file when hash_of is 'pdf'.
    document_sha256  TEXT NOT NULL CHECK (document_sha256 ~ '^[0-9a-f]{64}$'),
    hash_of          TEXT NOT NULL CHECK (hash_of IN ('text', 'pdf')),
    nda_document_id  UUID, -- the signed file when hash_of is 'pdf'
    -- Set when the signature stops standing (an edited draft, a replaced proposal). Rows are never deleted for that.
    voided_at        TIMESTAMPTZ,
    void_reason      TEXT NOT NULL DEFAULT '',
    CHECK (CASE subject
        WHEN 'deal_agreement' THEN deal_id IS NOT NULL AND agreement_kind <> ''
        WHEN 'loi_amendment' THEN deal_id IS NOT NULL AND amendment_id IS NOT NULL
        WHEN 'nda' THEN nda_signature_id IS NOT NULL
        WHEN 'handover_contract' THEN listing_id IS NOT NULL
        ELSE deal_id IS NOT NULL
    END)
);
CREATE INDEX signature_records_deal_idx ON signature_records (deal_id, subject, agreement_kind);
CREATE INDEX signature_records_nda_idx ON signature_records (nda_signature_id) WHERE nda_signature_id IS NOT NULL;
CREATE INDEX signature_records_listing_idx ON signature_records (listing_id) WHERE listing_id IS NOT NULL;
CREATE INDEX signature_records_signer_idx ON signature_records (signer_id);

-- Accepting an earnout now takes a typed name, like the seller note.
ALTER TABLE earnouts
    ADD COLUMN accepted_name TEXT NOT NULL DEFAULT '' CHECK (char_length(accepted_name) <= 120);
