-- Multi-currency (epic 30): listing currencies, display conversion and fee invoices.

-- Currencies a listing can be priced in. Each must also be one Escrow.com can settle (checked in code).
INSERT INTO platform_settings (key, value) VALUES
    ('supported_currencies', '["USD", "EUR", "GBP", "AUD", "CAD"]'),
    -- When on, a completed deal's success fee is invoiced to the seller as a separate Product Exit
    -- invoice, issued as already paid (escrow collected it). Turn on only after the VAT position is confirmed.
    ('broker_fee_invoicing', 'false')
ON CONFLICT (key) DO NOTHING;

-- Preferred currency for showing prices. Visitors get a guess from their browser locale instead.
ALTER TABLE users
    ADD COLUMN display_currency CHAR(3) CHECK (display_currency ~ '^[A-Z]{3}$');

-- Reference rates, quoted against the euro: rate_numeric units of `quote` per one EUR.
-- Refreshed daily by FXService from the ECB feed. Cross rates are computed in Go with big.Rat.
CREATE TABLE fx_rates (
    base         CHAR(3)       NOT NULL CHECK (base = 'EUR'),
    quote        CHAR(3)       NOT NULL CHECK (quote ~ '^[A-Z]{3}$'),
    rate_numeric NUMERIC(20,10) NOT NULL CHECK (rate_numeric > 0),
    as_of        DATE          NOT NULL,
    fetched_at   TIMESTAMPTZ   NOT NULL DEFAULT now(),
    PRIMARY KEY (base, quote)
);

-- The invoice issued for a deal's success fee (broker_fee_invoicing). Set once, so a run is never repeated.
ALTER TABLE deals
    ADD COLUMN broker_fee_invoice_id TEXT;
