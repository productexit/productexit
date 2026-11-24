-- Listing links: social profiles (one per platform) and labeled custom links.
-- Both are validated and normalized in internal/weblinks before they are stored.
ALTER TABLE products
    ADD COLUMN socials JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN custom_links JSONB NOT NULL DEFAULT '[]';
