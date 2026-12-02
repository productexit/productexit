-- F-28: products with nothing to verify by DNS (browser extensions, mobile apps,
-- API-only products) can list without verify_domain. NULL means the seller
-- claims a domain (the default, and the step stays required).
ALTER TABLE products
    ADD COLUMN no_domain_kind TEXT
    CHECK (no_domain_kind IN ('browser_extension', 'mobile_app', 'api_only', 'other'));
