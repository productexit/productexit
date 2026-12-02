-- F-19: the revenue connector after a sale. The seller's processor token is
-- their credential and never passes to the buyer. After ownership moves, the
-- seller's links import only while an earnout measurement still needs them and
-- are then disconnected automatically (retired_at). The buyer connects their
-- own account; its imports start at the month of the transfer (import_from),
-- so the months before the sale keep the seller's figures.

ALTER TABLE products
    ADD COLUMN ownership_transferred_at TIMESTAMPTZ;

UPDATE products p
   SET ownership_transferred_at = COALESCE(
       (SELECT max(a.created_at) FROM audit_log a
         WHERE a.action = 'deal.ownership_transferred' AND a.data->>'productId' = p.id::text),
       p.updated_at)
 WHERE p.former_owner_id IS NOT NULL;

ALTER TABLE product_sources
    ADD COLUMN import_from DATE,
    ADD COLUMN retired_at  TIMESTAMPTZ;
