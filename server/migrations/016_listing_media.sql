-- Listing media: a screenshot gallery and one featured video per product.

-- The seller's video link (YouTube, Vimeo or Loom). Empty = none. The embed
-- URL is derived from it on read, so only the link is stored.
ALTER TABLE products ADD COLUMN video_url TEXT NOT NULL DEFAULT '';

-- Gallery images, shown in position order. File lives in the upload directory.
CREATE TABLE product_images (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    file       TEXT NOT NULL,
    position   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX product_images_product_idx ON product_images (product_id, position, created_at);
