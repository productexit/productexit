-- Epic 32 phase B: paid listing boosts. A seller buys a boost package from the
-- billing catalog (metadata.grants = "boost"); fulfilment creates one
-- boost_campaigns row per entitlement, and staff run the ad by hand in Meta Ads
-- Manager (service/boosts.go). Phase C fills `external` and sets
-- fulfilment = 'meta_api' without changing this table's shape.
CREATE TABLE boost_campaigns (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entitlement_id     UUID NOT NULL UNIQUE REFERENCES entitlements (id),
    product_id         UUID NOT NULL REFERENCES products (id),
    listing_id         UUID NOT NULL REFERENCES listings (id),
    user_id            UUID NOT NULL REFERENCES users (id),
    package_key        TEXT NOT NULL,
    -- What the seller paid (0 for a staff grant); price - media is Product Exit's fee.
    price_cents        BIGINT NOT NULL DEFAULT 0 CHECK (price_cents >= 0),
    media_budget_cents BIGINT NOT NULL CHECK (media_budget_cents > 0),
    currency           TEXT NOT NULL DEFAULT 'USD',
    duration_days      INT NOT NULL CHECK (duration_days > 0),
    min_reach          INT NOT NULL CHECK (min_reach >= 0),
    status             TEXT NOT NULL CHECK (status IN (
                         'pending_approval', 'changes_requested', 'approved', 'scheduled', 'running',
                         'paused', 'completed', 'cancelled', 'rejected', 'needs_refund')),
    pause_reason       TEXT CHECK (pause_reason IN ('under_offer', 'mask_changed', 'staff', 'platform_rejected')),
    paused_at          TIMESTAMPTZ,
    -- copy, image keys, content_hash, version (models.BoostCreative)
    creative           JSONB NOT NULL,
    -- Staff's note when asking for changes, or the reason for a rejection.
    review_note        TEXT NOT NULL DEFAULT '' CHECK (char_length(review_note) <= 2000),
    seller_approved_at TIMESTAMPTZ,
    staff_approved_at  TIMESTAMPTZ,
    staff_approved_by  UUID REFERENCES users (id) ON DELETE SET NULL,
    starts_at          TIMESTAMPTZ,
    ends_at            TIMESTAMPTZ,
    paused_seconds     BIGINT NOT NULL DEFAULT 0 CHECK (paused_seconds >= 0),
    ended_at           TIMESTAMPTZ,
    end_reason         TEXT NOT NULL DEFAULT '',
    -- The results email (boost_ended) waits for late stats; see BoostService.
    results_due_at     TIMESTAMPTZ,
    results_sent_at    TIMESTAMPTZ,
    fulfilment         TEXT NOT NULL DEFAULT 'manual' CHECK (fulfilment IN ('manual', 'meta_api')),
    -- meta_campaign_id, adset/ad/creative ids (phase C) and desired_status
    -- (active | paused | stopped), which phase C's syncer makes Meta match.
    external           JSONB NOT NULL DEFAULT '{}'::jsonb,
    spend_cents        BIGINT NOT NULL DEFAULT 0 CHECK (spend_cents >= 0),
    impressions        BIGINT NOT NULL DEFAULT 0 CHECK (impressions >= 0),
    reach              BIGINT NOT NULL DEFAULT 0 CHECK (reach >= 0),
    clicks             BIGINT NOT NULL DEFAULT 0 CHECK (clicks >= 0),
    last_synced_at     TIMESTAMPTZ,
    -- When the listing or product last changed and was compared for a tightened mask.
    mask_checked_at    TIMESTAMPTZ,
    -- The refund the system computed; staff issue it in Stripe.
    refund_flagged_at  TIMESTAMPTZ,
    refund_reason      TEXT,
    refund_cents       BIGINT NOT NULL DEFAULT 0 CHECK (refund_cents >= 0),
    -- Set from charge.refunded (full or partial) on the boost's payment.
    refund_issued_at   TIMESTAMPTZ,
    refund_issued_cents BIGINT NOT NULL DEFAULT 0 CHECK (refund_issued_cents >= 0),
    -- "Would you boost again?" from the boost_ended email: yes | no.
    boost_again        TEXT CHECK (boost_again IN ('yes', 'no')),
    boost_again_at     TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status <> 'paused' OR (pause_reason IS NOT NULL AND paused_at IS NOT NULL))
);
CREATE UNIQUE INDEX boost_one_active_per_listing ON boost_campaigns (listing_id)
    WHERE status IN ('pending_approval', 'changes_requested', 'approved', 'scheduled', 'running', 'paused');
CREATE INDEX boost_campaigns_product_idx ON boost_campaigns (product_id, created_at DESC);
CREATE INDEX boost_campaigns_status_idx ON boost_campaigns (status, created_at);
CREATE INDEX boost_campaigns_refund_idx ON boost_campaigns (refund_flagged_at)
    WHERE refund_flagged_at IS NOT NULL AND refund_issued_at IS NULL;

CREATE TABLE boost_daily_stats (
    boost_id    UUID NOT NULL REFERENCES boost_campaigns (id) ON DELETE CASCADE,
    day         DATE NOT NULL,
    impressions BIGINT NOT NULL DEFAULT 0 CHECK (impressions >= 0),
    reach       BIGINT NOT NULL DEFAULT 0 CHECK (reach >= 0),
    clicks      BIGINT NOT NULL DEFAULT 0 CHECK (clicks >= 0),
    spend_cents BIGINT NOT NULL DEFAULT 0 CHECK (spend_cents >= 0),
    source      TEXT NOT NULL CHECK (source IN ('manual', 'meta_api')),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (boost_id, day)
);

-- Boost follow-ups for staff (pause or resume in Ads Manager, stop a campaign,
-- issue a refund) share the staff_tasks queue with the premium review call.
-- A listing has at most one review call; a boost has at most one OPEN task of
-- each kind.
ALTER TABLE staff_tasks DROP CONSTRAINT staff_tasks_kind_check;
ALTER TABLE staff_tasks ADD CONSTRAINT staff_tasks_kind_check
    CHECK (kind IN ('review_call', 'boost_pause', 'boost_resume', 'boost_stop', 'boost_refund'));
ALTER TABLE staff_tasks ADD COLUMN boost_id UUID REFERENCES boost_campaigns (id) ON DELETE CASCADE;
ALTER TABLE staff_tasks ADD COLUMN detail TEXT NOT NULL DEFAULT '' CHECK (char_length(detail) <= 500);
ALTER TABLE staff_tasks DROP CONSTRAINT staff_tasks_kind_listing_id_key;
CREATE UNIQUE INDEX staff_tasks_listing_kind_idx ON staff_tasks (kind, listing_id) WHERE boost_id IS NULL;
CREATE UNIQUE INDEX staff_tasks_boost_open_idx ON staff_tasks (kind, boost_id) WHERE boost_id IS NOT NULL AND status = 'open';

-- Off until the founders turn it on.
INSERT INTO platform_settings (key, value) VALUES ('boost_enabled', 'false')
ON CONFLICT (key) DO NOTHING;

-- Targeting staff use in Ads Manager (and phase C sends to Meta). Sanctioned
-- countries are removed every time it is read (loadSanctionedCountries).
INSERT INTO platform_settings (key, value) VALUES ('boost_targeting', '{
    "countries": ["US","CA","GB","AU","NZ","IE","DE","NL","SE","DK","NO","FI","FR","ES","IT","PT","AT","BE","CH","SG"],
    "ageMin": 25,
    "byCategory": {
        "saas": {"interests": ["Entrepreneurship", "Software as a service", "Indie Hackers"]},
        "default": {"interests": ["Entrepreneurship", "Small business"]}
    }
}')
ON CONFLICT (key) DO NOTHING;

-- Meta's special ad category (e.g. "FINANCIAL_PRODUCTS_SERVICES"), or null
-- until counsel and a test campaign decide.
INSERT INTO platform_settings (key, value) VALUES ('boost_special_ad_category', 'null')
ON CONFLICT (key) DO NOTHING;

-- Phase C's spend guard: media budgets of scheduled and running boosts stay under this (US cents).
INSERT INTO platform_settings (key, value) VALUES ('boost_max_open_budget_cents', '500000')
ON CONFLICT (key) DO NOTHING;
