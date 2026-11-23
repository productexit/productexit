-- Industry categories buyers filter by. Shape-based values from 002 are
-- remapped before the check changes, so existing products stay valid.

ALTER TABLE products DROP CONSTRAINT products_category_check;

UPDATE products SET category = CASE category
    WHEN 'fintech' THEN 'finance'
    WHEN 'marketing_sales' THEN 'marketing'
    WHEN 'horizontal_b2b' THEN 'productivity'
    WHEN 'vertical_saas' THEN 'other'
    WHEN 'ai_saas' THEN 'other'
    ELSE category
END;

ALTER TABLE products ADD CONSTRAINT products_category_check CHECK (category IN (
    'agriculture', 'construction', 'developer_tools', 'ecommerce',
    'education', 'energy', 'finance', 'food_and_beverage',
    'government', 'healthcare', 'hospitality', 'human_resources',
    'insurance', 'legal', 'logistics', 'manufacturing',
    'marketing', 'media', 'nonprofit', 'productivity',
    'professional_services', 'real_estate', 'retail', 'security',
    'other'
));
