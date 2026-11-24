-- Buyer membership (buyer_pro): early access to new listings, higher limits,
-- full metrics history, and a grace period for failed payments.

ALTER TABLE listings
    -- When non-members can see the listing: published_at + early_access_hours.
    ADD COLUMN public_at               TIMESTAMPTZ,
    ADD COLUMN early_access_opt_out    BOOLEAN NOT NULL DEFAULT FALSE,
    -- When saved searches were matched against the public listing. Publishing
    -- clears it; the default keeps rows inserted any other way from alerting.
    ADD COLUMN public_matched_at       TIMESTAMPTZ DEFAULT now();
UPDATE listings SET public_at = published_at WHERE published_at IS NOT NULL;
CREATE INDEX listings_public_unmatched_idx ON listings (public_at)
    WHERE status = 'published' AND public_matched_at IS NULL;

-- Access continues until here while Stripe retries a failed subscription payment.
ALTER TABLE entitlements ADD COLUMN grace_until TIMESTAMPTZ;

INSERT INTO platform_settings (key, value) VALUES
    ('early_access_hours', '48'),
    ('billing_grace_days', '7'),
    ('free_saved_search_limit', '3'),
    ('free_watchlist_limit', '25')
ON CONFLICT (key) DO NOTHING;
