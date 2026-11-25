-- The part of the success fee that sits on a seller note. It is recorded when the
-- note is agreed and billed to the seller once invoicing exists (epic 28.2).
CREATE TABLE deal_fee_receivables (
    deal_id      UUID PRIMARY KEY REFERENCES deals (id) ON DELETE RESTRICT,
    seller_id    UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0),
    currency     CHAR(3) NOT NULL,
    status       TEXT NOT NULL DEFAULT 'due' CHECK (status IN ('due', 'billed', 'paid')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
