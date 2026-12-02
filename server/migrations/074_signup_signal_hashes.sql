-- B-20 / B-21: signup signals.
--
-- The "device" signal was a hash of the raw User-Agent, which everyone on the
-- same browser and OS shares, so referral and shill checks matched unrelated
-- people. It is no longer computed or compared. The column stays (blank) so
-- the previous release, which still reads it, keeps working during a deploy.
--
-- Signup IP hashes were unsalted SHA-256, which can be reversed by trying
-- every IPv4 address. New ones are HMAC-SHA256 under a key derived from
-- JWT_SECRET. Raw addresses were never stored, so old hashes can't be rehashed;
-- they are cleared. Blank never matches (the IP comparison for referrals only
-- spans 24 hours anyway). The columns are NOT NULL DEFAULT '', so blank is
-- their "no value".
UPDATE users
SET signup_ip_hash = '', signup_device_hash = ''
WHERE signup_ip_hash <> '' OR signup_device_hash <> '';

COMMENT ON COLUMN users.signup_device_hash IS 'Unused since migration 074 (always blank). Drop in a later release.';
COMMENT ON COLUMN users.signup_ip_hash IS 'HMAC-SHA256 of the signup IP under a key derived from JWT_SECRET; blank when unknown.';
