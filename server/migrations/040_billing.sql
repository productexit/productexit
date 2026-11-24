-- Platform billing: Stripe customers, a catalog of things Product Exit sells,
-- what users bought, and what they are entitled to. Features check
-- entitlements, never Stripe.

CREATE TABLE billing_customers (
    user_id            UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    stripe_customer_id TEXT NOT NULL UNIQUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Code refers to a product by key, never by Stripe price id. A price is
-- immutable in Stripe, so changing the amount creates a new one.
CREATE TABLE billing_products (
    key               TEXT PRIMARY KEY CHECK (key ~ '^[a-z][a-z0-9_]{1,60}$'),
    name              TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    description       TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    kind              TEXT NOT NULL CHECK (kind IN ('one_time', 'subscription')),
    amount_cents      BIGINT NOT NULL CHECK (amount_cents > 0),
    currency          TEXT NOT NULL DEFAULT 'usd' CHECK (currency ~ '^[a-z]{3}$'),
    interval          TEXT NOT NULL DEFAULT '' CHECK (interval IN ('', 'month', 'year')),
    active            BOOLEAN NOT NULL DEFAULT true,
    stripe_product_id TEXT NOT NULL DEFAULT '',
    stripe_price_id   TEXT NOT NULL DEFAULT '',
    -- duration_days (one-time grants), subject ("listing" | "user")
    metadata          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((kind = 'subscription') = (interval <> ''))
);

CREATE TABLE entitlements (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_key  TEXT NOT NULL REFERENCES billing_products (key) ON DELETE RESTRICT,
    subject_type TEXT NOT NULL CHECK (subject_type IN ('listing', 'user')),
    -- A user-level entitlement uses the user's own id.
    subject_id   UUID NOT NULL,
    starts_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at      TIMESTAMPTZ,
    source       TEXT NOT NULL CHECK (source IN ('checkout', 'subscription', 'admin', 'referral')),
    stripe_ref   TEXT NOT NULL DEFAULT '',
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX entitlements_lookup_idx ON entitlements (user_id, product_key, subject_type, subject_id);
CREATE UNIQUE INDEX entitlements_subscription_idx ON entitlements (stripe_ref) WHERE source = 'subscription' AND stripe_ref <> '';
CREATE UNIQUE INDEX entitlements_checkout_idx ON entitlements (stripe_ref, product_key) WHERE source = 'checkout' AND stripe_ref <> '';

-- One row per Checkout Session (created before the redirect, so the return
-- page can say "processing") and one per later subscription invoice.
CREATE TABLE billing_purchases (
    id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_key                TEXT NOT NULL REFERENCES billing_products (key) ON DELETE RESTRICT,
    subject_type               TEXT NOT NULL CHECK (subject_type IN ('listing', 'user')),
    subject_id                 UUID NOT NULL,
    status                     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'refunded', 'expired')),
    amount_cents               BIGINT NOT NULL DEFAULT 0 CHECK (amount_cents >= 0),
    currency                   TEXT NOT NULL DEFAULT 'usd',
    stripe_checkout_session_id TEXT UNIQUE,
    stripe_invoice_id          TEXT UNIQUE,
    stripe_payment_intent      TEXT NOT NULL DEFAULT '',
    entitlement_id             UUID REFERENCES entitlements (id) ON DELETE SET NULL,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT now(),
    paid_at                    TIMESTAMPTZ
);
CREATE INDEX billing_purchases_user_idx ON billing_purchases (user_id, created_at DESC);
CREATE INDEX billing_purchases_payment_idx ON billing_purchases (stripe_payment_intent) WHERE stripe_payment_intent <> '';

-- Stripe retries and replays events; each is applied once.
CREATE TABLE stripe_events_processed (
    event_id     TEXT PRIMARY KEY,
    type         TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Needs Stripe Tax set up on the Stripe account before it is turned on.
INSERT INTO platform_settings (key, value) VALUES ('billing_automatic_tax', 'false');
