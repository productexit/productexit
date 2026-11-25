-- Referral program (epic 24).

ALTER TABLE users
    -- Eight characters from the referral alphabet. Made on first use, so an
    -- existing account doesn't need a backfill.
    ADD COLUMN referral_code    TEXT UNIQUE CHECK (referral_code IS NULL OR referral_code ~ '^[A-Za-z0-9]{8}$'),
    ADD COLUMN referred_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    -- Hashes, never raw values, used only to spot a referrer signing up themselves.
    ADD COLUMN signup_ip_hash     TEXT NOT NULL DEFAULT '',
    ADD COLUMN signup_device_hash TEXT NOT NULL DEFAULT '';

-- One row per referred account. Flagged rows wait for an admin before any reward is earned.
CREATE TABLE referrals (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    referrer_id      UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    referred_user_id UUID NOT NULL UNIQUE REFERENCES users (id) ON DELETE RESTRICT,
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'flagged', 'void')),
    flags            TEXT[] NOT NULL DEFAULT '{}',
    perk_granted_at  TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at       TIMESTAMPTZ,
    CHECK (referrer_id <> referred_user_id)
);
CREATE INDEX referrals_referrer_idx ON referrals (referrer_id);
CREATE INDEX referrals_flagged_idx ON referrals (created_at) WHERE status = 'flagged';

-- A reward is earned once per deal, when the referred seller's deal completes.
CREATE TABLE referral_rewards (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    referrer_id       UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    deal_id           UUID NOT NULL UNIQUE REFERENCES deals (id) ON DELETE RESTRICT,
    amount_cents     BIGINT NOT NULL CHECK (amount_cents >= 0),
    currency         CHAR(3) NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'paid', 'void')),
    -- Held until the refund window has passed, then approved by the worker.
    available_at     TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    approved_at      TIMESTAMPTZ,
    paid_at          TIMESTAMPTZ,
    paid_by          UUID REFERENCES users (id) ON DELETE SET NULL,
    payout_reference TEXT NOT NULL DEFAULT '' CHECK (char_length(payout_reference) <= 200),
    void_reason      TEXT NOT NULL DEFAULT '' CHECK (char_length(void_reason) <= 500)
);
CREATE INDEX referral_rewards_referrer_idx ON referral_rewards (referrer_id, status);
CREATE INDEX referral_rewards_due_idx ON referral_rewards (available_at) WHERE status = 'pending';

-- W-9 forms, visible only to admins. Stored in Postgres, like proof of funds.
CREATE TABLE referral_tax_forms (
    user_id      UUID PRIMARY KEY REFERENCES users (id) ON DELETE RESTRICT,
    filename     TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 200),
    content_type TEXT NOT NULL,
    data         BYTEA NOT NULL,
    uploaded_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO platform_settings (key, value) VALUES
    ('referral_reward_bps', '2000'),
    ('referral_hold_days', '14'),
    -- Payouts above this in a calendar year need a W-9 on file ($600).
    ('referral_w9_threshold_cents', '60000')
ON CONFLICT (key) DO NOTHING;
