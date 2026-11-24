-- Escrow.com funds deals. Each row is one Escrow.com transaction for a deal.
-- A cancelled transaction (nobody paid) can be replaced by a new one; at most
-- one other transaction exists per deal. Escrow.com holds the money: these
-- rows mirror its state and are never the source of truth for funds.
CREATE TABLE escrow_transactions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id       UUID NOT NULL REFERENCES deals (id) ON DELETE RESTRICT,
    provider      TEXT NOT NULL CHECK (provider IN ('escrow_com')),
    provider_ref  TEXT NOT NULL,                      -- Escrow.com transaction id
    reference     TEXT NOT NULL CHECK (char_length(reference) BETWEEN 1 AND 24),
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'funded', 'released', 'refunded', 'cancelled')),
    amount_cents  BIGINT NOT NULL CHECK (amount_cents > 0),
    fee_cents     BIGINT NOT NULL CHECK (fee_cents >= 0),
    currency      CHAR(3) NOT NULL,
    buyer_agreed  BOOLEAN NOT NULL DEFAULT false,
    seller_agreed BOOLEAN NOT NULL DEFAULT false,
    synced_at     TIMESTAMPTZ,
    created_by    UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_ref),
    UNIQUE (provider, reference)
);
CREATE UNIQUE INDEX escrow_transactions_one_live ON escrow_transactions (deal_id) WHERE status <> 'cancelled';
CREATE INDEX escrow_transactions_open_idx ON escrow_transactions (synced_at NULLS FIRST)
    WHERE status IN ('pending', 'funded');

-- Who pays Escrow.com's own fee: buyer (Escrow.com's default), seller, or split.
INSERT INTO platform_settings (key, value) VALUES ('escrow_fee_payer', '"buyer"')
    ON CONFLICT (key) DO NOTHING;
