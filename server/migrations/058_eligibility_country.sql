-- Age / eligibility attestation and country of residence (launch-readiness L-5).
--
-- Both columns are nullable. Accounts created before this migration, and tests
-- that insert users directly, keep loading. HTTP signup requires an attestation
-- and a country. Opening a deal refuses a party with no country, or a country
-- on the comprehensive-sanctions denylist in models/country.go.
-- Stripe Identity and Escrow.com do the deeper screening. This is not an OFAC API.

ALTER TABLE users
    ADD COLUMN residence_country TEXT,
    ADD COLUMN eligibility_attested_at TIMESTAMPTZ;

ALTER TABLE users
    ADD CONSTRAINT users_residence_country_chk
        CHECK (residence_country IS NULL OR residence_country ~ '^[A-Z]{2}$');
