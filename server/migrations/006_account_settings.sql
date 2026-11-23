-- Seller account preferences. Email delivery is not built yet; these flags
-- are what that mail will respect.

ALTER TABLE users
    ADD COLUMN notify_offers BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN notify_bids BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN notify_deals BOOLEAN NOT NULL DEFAULT TRUE;
