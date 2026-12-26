-- An NDA can hide who the seller is ('seller' in products.nda_hidden). A buyer
-- then knows them only by the listing, and can still block them from their
-- conversation. listing_id is the listing they were blocked through, so the
-- list of blocked people names them only once that listing does. It has no
-- foreign key: after the listing is deleted, the name stays hidden.
ALTER TABLE user_blocks ADD COLUMN listing_id UUID;
