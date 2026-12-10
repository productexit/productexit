-- An admin can waive Product Exit's success fee for one seller. While it is
-- set, a deal opened on that seller's listing records fee_bps = 0, so the
-- Escrow.com transaction carries no broker_fee item. The fee is snapshotted
-- when a deal opens, so a change never alters a deal already open.
ALTER TABLE users
    ADD COLUMN success_fee_waived BOOLEAN NOT NULL DEFAULT false;
