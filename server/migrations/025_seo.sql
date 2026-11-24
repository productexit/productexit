-- Category landing pages (/c/<category>): an intro paragraph marketing can edit.

CREATE TABLE category_pages (
    category   TEXT PRIMARY KEY CHECK (category IN (
                   'agriculture', 'construction', 'developer_tools', 'ecommerce',
                   'education', 'energy', 'finance', 'food_and_beverage',
                   'government', 'healthcare', 'hospitality', 'human_resources',
                   'insurance', 'legal', 'logistics', 'manufacturing',
                   'marketing', 'media', 'nonprofit', 'productivity',
                   'professional_services', 'real_estate', 'retail', 'security',
                   'other')),
    intro      TEXT NOT NULL CHECK (char_length(intro) BETWEEN 1 AND 1200),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL
);

INSERT INTO category_pages (category, intro)
SELECT c, 'Software businesses for sale in ' || replace(c, '_', ' ') || '. Every listing on Sellbility shows the seller''s figures, marks what Sellbility has verified, and closes through an escrow-protected handover.'
FROM unnest(ARRAY[
    'agriculture', 'construction', 'developer_tools', 'ecommerce', 'education', 'energy', 'finance',
    'food_and_beverage', 'government', 'healthcare', 'hospitality', 'human_resources', 'insurance', 'legal',
    'logistics', 'manufacturing', 'marketing', 'media', 'nonprofit', 'productivity', 'professional_services',
    'real_estate', 'retail', 'security', 'other']) AS c;
