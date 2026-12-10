-- A negotiated referral share for one referrer. NULL uses
-- platform_settings.referral_reward_bps (20% of the success fee by default).
-- Read when a reward is earned (deal completion, or a cleared flag), so a
-- change never alters a reward already earned.
ALTER TABLE users
    ADD COLUMN referral_reward_bps INTEGER
        CHECK (referral_reward_bps IS NULL OR referral_reward_bps BETWEEN 0 AND 10000);
