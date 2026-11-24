-- Paddle and Lemon Squeezy link with a seller's read-only API key. As with
-- Stripe, one provider account backs one product at a time: external_ref is the
-- account id (Lemon Squeezy user) or a fingerprint of the key (Paddle).

DROP INDEX product_sources_stripe_account_uidx;
CREATE UNIQUE INDEX product_sources_revenue_account_uidx
    ON product_sources (kind, external_ref)
    WHERE kind IN ('stripe', 'paddle', 'lemon_squeezy') AND disconnected_at IS NULL AND access_token_enc IS NOT NULL;
