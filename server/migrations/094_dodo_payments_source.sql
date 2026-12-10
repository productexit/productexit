-- Dodo Payments links with a seller's read-only API key, like Paddle and Lemon
-- Squeezy. external_ref is the Dodo business id; one account backs one product.

ALTER TABLE product_sources DROP CONSTRAINT product_sources_kind_check;
ALTER TABLE product_sources ADD CONSTRAINT product_sources_kind_check
    CHECK (kind IN ('github', 'stripe', 'paddle', 'lemon_squeezy', 'dodo_payments', 'plausible', 'domain'));

ALTER TABLE product_metrics DROP CONSTRAINT product_metrics_source_check;
ALTER TABLE product_metrics ADD CONSTRAINT product_metrics_source_check
    CHECK (source IN ('self_reported', 'stripe', 'paddle', 'lemon_squeezy', 'dodo_payments'));

DROP INDEX product_sources_due_idx;
CREATE INDEX product_sources_due_idx
    ON product_sources (next_sync_at)
    WHERE disconnected_at IS NULL AND kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments');

DROP INDEX product_sources_revenue_account_uidx;
CREATE UNIQUE INDEX product_sources_revenue_account_uidx
    ON product_sources (kind, external_ref)
    WHERE kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments') AND disconnected_at IS NULL AND access_token_enc IS NOT NULL;

-- Name Dodo Payments wherever the unpublished legal drafts list the revenue
-- providers. Published versions are immutable and are left alone.
UPDATE legal_documents
   SET body_markdown = replace(replace(replace(replace(replace(body_markdown,
       'revenue imported from Stripe, Paddle or Lemon Squeezy,',
       'revenue imported from Stripe, Paddle, Lemon Squeezy or Dodo Payments,'),
       'Checkr, GitHub, Paddle, Lemon Squeezy, Plausible and Cloudflare.',
       'Checkr, GitHub, Paddle, Lemon Squeezy, Dodo Payments, Plausible and Cloudflare.'),
       'such as Stripe, Paddle, Lemon Squeezy, Plausible or GitHub,',
       'such as Stripe, Paddle, Lemon Squeezy, Dodo Payments, Plausible or GitHub,'),
       '- Revenue (Stripe, Paddle, Lemon Squeezy):',
       '- Revenue (Stripe, Paddle, Lemon Squeezy, Dodo Payments):'),
       '| Stripe (Connect), Paddle, Lemon Squeezy |',
       '| Stripe (Connect), Paddle, Lemon Squeezy, Dodo Payments |')
 WHERE published_at IS NULL
   AND body_markdown LIKE '%Lemon Squeezy%';
