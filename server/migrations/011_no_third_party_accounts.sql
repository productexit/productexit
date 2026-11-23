-- A seller can finish the account inventory by saying the product has none.
ALTER TABLE products
    ADD COLUMN no_third_party_accounts BOOLEAN NOT NULL DEFAULT false;
