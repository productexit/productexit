-- Seller note countersignature (epic 28.2) and billing of the fee on a seller note.

-- The buyer countersigns the note once the seller has accepted it, so both parties sign.
ALTER TABLE seller_notes
    ADD COLUMN buyer_signed_name TEXT NOT NULL DEFAULT '' CHECK (char_length(buyer_signed_name) <= 120),
    ADD COLUMN buyer_signed_at   TIMESTAMPTZ,
    ADD CONSTRAINT seller_notes_countersign_check CHECK (buyer_signed_at IS NULL OR status = 'accepted');

-- The fee on the note is invoiced to the seller through Stripe once the deal completes.
ALTER TABLE deal_fee_receivables
    ADD COLUMN stripe_invoice_id TEXT,
    ADD COLUMN billed_at         TIMESTAMPTZ,
    ADD COLUMN paid_at           TIMESTAMPTZ;

-- Off by default: invoices are only sent when the platform owner turns this on.
INSERT INTO platform_settings (key, value) VALUES ('seller_note_fee_billing', 'false');
