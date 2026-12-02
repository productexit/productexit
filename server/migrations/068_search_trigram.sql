-- F-24: marketplace search. Trigram GIN indexes back the substring (ILIKE) match
-- and a typo-tolerant match on the same four fields the search already covers:
-- name, tagline, category and tech stack. Description is deliberately not
-- indexed. One index per field (never a combined one), so the query can keep
-- applying the NDA mask to the name and tech stack separately.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- array_to_string is only STABLE; for text[] of plain text it is safe to index.
CREATE FUNCTION pe_tech_text(text[]) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$ SELECT array_to_string($1, ' ') $$;

CREATE INDEX products_name_trgm_idx ON products USING GIN (name gin_trgm_ops);
CREATE INDEX products_tagline_trgm_idx ON products USING GIN (tagline gin_trgm_ops);
CREATE INDEX products_category_trgm_idx ON products USING GIN ((replace(category, '_', ' ')) gin_trgm_ops);
CREATE INDEX products_tech_trgm_idx ON products USING GIN (pe_tech_text(tech_stack) gin_trgm_ops);
