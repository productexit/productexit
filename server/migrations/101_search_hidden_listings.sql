-- Listings that stay on the marketplace but out of search engines: their page is
-- noindex, and the sitemap and the crawlers' links leave them out. The value is
-- a JSON array of listing ids.
--
-- The id below is production's "Sample auction (not for sale)", which App Review
-- needs to see. It matches nothing in other databases.
INSERT INTO platform_settings (key, value) VALUES ('search_hidden_listings', '["699edddf-6505-4c8b-85cd-c27c2924a509"]')
ON CONFLICT (key) DO NOTHING;
