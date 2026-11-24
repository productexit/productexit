-- Verified revenue: Stripe Connect (read-only OAuth) and the importer's state.

ALTER TABLE product_sources DROP CONSTRAINT product_sources_kind_check;
ALTER TABLE product_sources ADD CONSTRAINT product_sources_kind_check
    CHECK (kind IN ('github', 'stripe', 'paddle', 'lemon_squeezy', 'plausible', 'domain'));

ALTER TABLE product_sources
    -- AES-GCM ciphertext of the seller's access token (base64). Never returned.
    ADD COLUMN access_token_enc TEXT,
    ADD COLUMN sync_status      TEXT NOT NULL DEFAULT 'idle' CHECK (sync_status IN ('idle', 'syncing', 'error')),
    ADD COLUMN sync_note        TEXT NOT NULL DEFAULT '',
    ADD COLUMN next_sync_at     TIMESTAMPTZ,
    ADD COLUMN disconnected_at  TIMESTAMPTZ;

-- One Stripe account backs one product at a time (409 SOURCE_ALREADY_LINKED).
-- Only real links hold a token; demo rows seeded with a label don't.
CREATE UNIQUE INDEX product_sources_stripe_account_uidx
    ON product_sources (external_ref)
    WHERE kind = 'stripe' AND disconnected_at IS NULL AND access_token_enc IS NOT NULL;

CREATE INDEX product_sources_due_idx
    ON product_sources (next_sync_at)
    WHERE disconnected_at IS NULL AND kind IN ('stripe', 'paddle', 'lemon_squeezy');

-- Historical rows survive a disconnect and say when the source stopped feeding them.
ALTER TABLE product_metrics
    ADD COLUMN source_disconnected_at TIMESTAMPTZ,
    ADD COLUMN original_currency      CHAR(3),
    ADD COLUMN original_mrr_cents     BIGINT CHECK (original_mrr_cents >= 0);

-- Month-end FX rates until a rates provider exists: units of USD per one unit of the currency.
INSERT INTO platform_settings (key, value) VALUES
    ('fx_rates_usd', '{"USD": 1, "EUR": 1.08, "GBP": 1.27, "CAD": 0.73, "AUD": 0.65, "CHF": 1.12, "JPY": 0.0065}')
ON CONFLICT (key) DO NOTHING;
