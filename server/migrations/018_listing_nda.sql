-- NDA-gated listings. A seller can require buyers to sign an NDA (the
-- built-in one or their own PDF) before chosen parts of the listing are shown.
-- Hidden sections are stripped server-side until the seller approves the
-- signature, so they never reach the client.

-- Custom NDA documents. Old versions are kept while a signature refers to them.
CREATE TABLE nda_documents (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id   UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    data         BYTEA NOT NULL,
    sha256       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX nda_documents_product_idx ON nda_documents (product_id);

-- none | builtin | custom. nda_hidden is kept when the NDA is turned off, so
-- turning it back on restores the seller's choices; it only applies when the
-- mode is not 'none'.
ALTER TABLE products
    ADD COLUMN nda_mode TEXT NOT NULL DEFAULT 'none' CHECK (nda_mode IN ('none', 'builtin', 'custom')),
    ADD COLUMN nda_hidden TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN nda_document_id UUID REFERENCES nda_documents (id) ON DELETE SET NULL;

-- One signature per buyer per product. The signed text (built-in) or the
-- document (custom) is kept exactly as signed.
CREATE TABLE nda_signatures (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id     UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    listing_id     UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    signer_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind           TEXT NOT NULL CHECK (kind IN ('builtin', 'custom')),
    document_id    UUID REFERENCES nda_documents (id),
    agreement_text TEXT NOT NULL,
    signed_name    TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'declined')),
    signed_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at     TIMESTAMPTZ,
    UNIQUE (product_id, signer_id),
    CHECK ((kind = 'custom') = (document_id IS NOT NULL))
);
CREATE INDEX nda_signatures_product_idx ON nda_signatures (product_id, status, signed_at DESC);
CREATE INDEX nda_signatures_signer_idx ON nda_signatures (signer_id);
