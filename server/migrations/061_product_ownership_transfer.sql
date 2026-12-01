-- A completed sale moves the product to the buyer. former_owner_id is the
-- seller, and it is what their read-only Studio archive is queried by.
-- Revenue tokens stay on the product source row (the seller disconnects them);
-- they are not copied onto the buyer.

ALTER TABLE products
    ADD COLUMN former_owner_id UUID REFERENCES users (id) ON DELETE RESTRICT;

CREATE INDEX products_former_owner_idx ON products (former_owner_id)
    WHERE former_owner_id IS NOT NULL;
