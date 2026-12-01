-- Executed copies of signed documents (launch-readiness L-4).
--
-- executed_documents holds one row per fully signed document. It is also the
-- work queue: a background loop adds a row once every required party has signed,
-- then renders the PDFs. executed_copies holds one PDF per party, because each
-- party's certificate shows their own IP address and browser, never the other's.
--
-- Neither table references the deal or signature it came from, so a party keeps
-- their copy if that row is later removed.
CREATE TABLE executed_documents (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- What was signed, e.g. 'agreement:<deal>:<kind>' or 'nda:<signature>'. Once only.
    source_key       TEXT NOT NULL UNIQUE CHECK (char_length(source_key) BETWEEN 1 AND 200),
    kind             TEXT NOT NULL CHECK (kind IN ('deal_agreement', 'loi_amendment', 'nda', 'seller_note', 'earnout')),
    deal_id          UUID,
    agreement_kind   TEXT NOT NULL DEFAULT '', -- deal_agreements.kind, including 'loi'
    amendment_id     UUID,
    nda_signature_id UUID,
    product_id       UUID NOT NULL,
    listing_id       UUID NOT NULL,
    buyer_id         UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    seller_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    signed_at        TIMESTAMPTZ NOT NULL, -- the last required signature
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready')),
    -- Set when the copies are rendered.
    title            TEXT NOT NULL DEFAULT '' CHECK (char_length(title) <= 200),
    document_sha256  TEXT NOT NULL DEFAULT '' CHECK (document_sha256 = '' OR document_sha256 ~ '^[0-9a-f]{64}$'),
    -- False when no signature audit record exists (signed before migration 057).
    audit_recorded   BOOLEAN NOT NULL DEFAULT false,
    generated_at     TIMESTAMPTZ,
    -- Retries.
    attempts         INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error       TEXT NOT NULL DEFAULT '' CHECK (char_length(last_error) <= 500),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status = 'ready') = (generated_at IS NOT NULL))
);
CREATE INDEX executed_documents_queue_idx ON executed_documents (next_attempt_at) WHERE status = 'pending';
CREATE INDEX executed_documents_deal_idx ON executed_documents (deal_id) WHERE deal_id IS NOT NULL;
CREATE INDEX executed_documents_buyer_idx ON executed_documents (buyer_id, signed_at DESC);
CREATE INDEX executed_documents_seller_idx ON executed_documents (seller_id, signed_at DESC);

-- One party's PDF. The bytes are in blob storage under storage_key.
CREATE TABLE executed_copies (
    document_id UUID NOT NULL REFERENCES executed_documents (id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('buyer', 'seller')),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    filename    TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 200),
    storage_key TEXT NOT NULL UNIQUE CHECK (char_length(storage_key) BETWEEN 1 AND 300),
    size_bytes  BIGINT NOT NULL CHECK (size_bytes > 0),
    sha256      TEXT NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'), -- of the PDF itself
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (document_id, role),
    UNIQUE (document_id, user_id)
);
CREATE INDEX executed_copies_user_idx ON executed_copies (user_id);

-- A stored executed copy never changes.
CREATE FUNCTION executed_copy_is_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'an executed document cannot be changed';
END $$;

CREATE TRIGGER executed_copies_immutable BEFORE UPDATE ON executed_copies
    FOR EACH ROW EXECUTE FUNCTION executed_copy_is_immutable();

CREATE TRIGGER executed_documents_immutable BEFORE UPDATE ON executed_documents
    FOR EACH ROW WHEN (OLD.status = 'ready') EXECUTE FUNCTION executed_copy_is_immutable();
