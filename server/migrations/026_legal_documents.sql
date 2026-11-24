-- Versioned legal documents and proof of who accepted which version.

CREATE TABLE legal_documents (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind                  TEXT NOT NULL CHECK (kind IN ('terms', 'privacy', 'fees', 'acceptable_use', 'cookies')),
    version               INT NOT NULL CHECK (version >= 1),
    body_markdown         TEXT NOT NULL CHECK (char_length(body_markdown) BETWEEN 1 AND 200000),
    effective_at          TIMESTAMPTZ NOT NULL,
    published_at          TIMESTAMPTZ,
    -- Material changes: signed-in users must accept before their next market action.
    requires_reacceptance BOOLEAN NOT NULL DEFAULT FALSE,
    created_by            UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (kind, version)
);
-- One draft per kind at a time.
CREATE UNIQUE INDEX legal_documents_one_draft ON legal_documents (kind) WHERE published_at IS NULL;

-- A published version is evidence of what people agreed to: it never changes.
CREATE FUNCTION legal_documents_immutable() RETURNS trigger AS $$
BEGIN
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'published legal documents are immutable';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER legal_documents_immutable BEFORE UPDATE OR DELETE ON legal_documents
    FOR EACH ROW EXECUTE FUNCTION legal_documents_immutable();

CREATE TABLE legal_acceptances (
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    document_id UUID NOT NULL REFERENCES legal_documents (id) ON DELETE RESTRICT,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, document_id)
);
CREATE INDEX legal_acceptances_document_idx ON legal_acceptances (document_id);

-- Placeholder copy: the real text must come from counsel. The fee page's
-- {{...}} values are filled from platform_settings when it is shown.
INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at) VALUES
('terms', 1, E'# Terms of Service\n\n> Placeholder text. Replace it with the terms counsel provides before launch.\n\nBy creating an account or using Sellbility you agree to these terms.\n\n## Using Sellbility\n\nSellbility is a marketplace for buying and selling software businesses. Sellers are responsible for the accuracy of their listings. Buyers are responsible for their own due diligence.\n\n## Payments\n\nDeal payments are held and released by Escrow.com. Sellbility is the broker and charges the fees on the Fees page.\n', now(), now()),
('privacy', 1, E'# Privacy Policy\n\n> Placeholder text. Replace it with the policy counsel provides before launch.\n\nSellbility collects the information you give us (account details, listings, messages) and the information needed to run the marketplace (sign-in sessions and audit records). We do not sell personal data.\n', now(), now()),
('fees', 1, E'# Fees\n\n- **Success fee:** {{success_fee_percent}} of the sale price, charged to the seller when a deal completes.\n- **Escrow.com fee:** paid by {{escrow_fee_payer}}.\n- Listing a product and browsing the marketplace are free.\n\nThese figures are read from the platform''s live settings, so this page always matches what is charged.\n', now(), now()),
('acceptable_use', 1, E'# Acceptable Use Policy\n\n> Placeholder text. Replace it with the policy counsel provides before launch.\n\nDo not list products you do not own, misstate revenue or users, sell prohibited businesses, harass other members, or move deals off Sellbility to avoid escrow.\n', now(), now()),
('cookies', 1, E'# Cookie Policy\n\nSellbility uses only essential cookies: a sign-in cookie that keeps you logged in. Our analytics are cookieless. We do not use advertising or tracking cookies.\n', now(), now());

-- Everyone who exists before this migration is treated as having accepted v1 of the terms and privacy policy.
INSERT INTO legal_acceptances (user_id, document_id)
SELECT u.id, d.id FROM users u CROSS JOIN legal_documents d WHERE d.kind IN ('terms', 'privacy') AND d.version = 1;
