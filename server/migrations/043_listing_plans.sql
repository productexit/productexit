-- Paid listing plans (basic, plus, premium) and featured placements.

ALTER TABLE listings
    ADD COLUMN plan                TEXT NOT NULL DEFAULT 'basic' CHECK (plan IN ('basic', 'plus', 'premium')),
    -- The paid or granted entitlement behind the plan. Revoking it (a refund)
    -- drops the listing back to basic.
    ADD COLUMN plan_entitlement_id UUID REFERENCES entitlements (id) ON DELETE SET NULL,
    -- Snapshotted when the plan is applied, so a settings change never alters
    -- what a seller already bought.
    ADD COLUMN plan_fee_bps        INTEGER CHECK (plan_fee_bps BETWEEN 0 AND 10000),
    ADD COLUMN plan_homepage_days  INTEGER NOT NULL DEFAULT 0 CHECK (plan_homepage_days BETWEEN 0 AND 365),
    ADD COLUMN homepage_until      TIMESTAMPTZ,
    -- The plan a seller went to Checkout for: the payment publishes the draft.
    ADD COLUMN requested_plan      TEXT NOT NULL DEFAULT '' CHECK (requested_plan IN ('', 'plus', 'premium')),
    -- Staff removed the listing for a platform fault, so the plan should be refunded.
    ADD COLUMN plan_refund_due_at  TIMESTAMPTZ;

-- One purchase pays for one listing.
CREATE UNIQUE INDEX listings_plan_entitlement_idx ON listings (plan_entitlement_id) WHERE plan_entitlement_id IS NOT NULL;

-- Manual follow-ups staff owe a customer, such as the premium review call.
CREATE TABLE staff_tasks (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind         TEXT NOT NULL CHECK (kind IN ('review_call')),
    listing_id   UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done')),
    note         TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    completed_by UUID REFERENCES users (id) ON DELETE SET NULL,
    UNIQUE (kind, listing_id)
);
CREATE INDEX staff_tasks_open_idx ON staff_tasks (created_at) WHERE status = 'open';

-- Prices live in the billing catalog under productKey. feeBps replaces
-- success_fee_bps on deals from that listing.
INSERT INTO platform_settings (key, value) VALUES ('listing_plans', '{
    "basic":   {},
    "plus":    {"productKey": "listing_plan_plus"},
    "premium": {"productKey": "listing_plan_premium", "feeBps": 350, "homepageDays": 7}
}')
ON CONFLICT (key) DO NOTHING;
