-- Sanctioned countries of residence as a platform setting (launch-readiness L-5).
--
-- The denylist was hard-coded in models/country.go (migration 058). It is now
-- read from platform_settings, so counsel's list can change without a release,
-- and it is checked at every step where someone enters a deal or is paid:
-- offer, counter-offer, bid, deal open, escrow start, and referral payout.
-- See docs/legal/regulatory-position.md.
--
-- The shipped value is the list from 058. Syria's program was revoked in 2025;
-- whether SY stays, and whether RU, BY or others are added, is for counsel.
-- A missing, unreadable or empty value falls back to the built-in defaults
-- (models.DefaultSanctionedCountries), never to "nobody is refused".

INSERT INTO platform_settings (key, value) VALUES
    ('sanctioned_residence_countries', '["CU", "IR", "KP", "SY"]')
ON CONFLICT (key) DO NOTHING;
