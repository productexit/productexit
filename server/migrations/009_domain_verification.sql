-- DNS TXT challenges that prove a seller controls a product's domain.
-- The token is the secret in the TXT value. It is replaced each time a check starts.

CREATE TABLE domain_challenges (
    product_id UUID PRIMARY KEY REFERENCES products (id) ON DELETE CASCADE,
    domain     TEXT NOT NULL CHECK (char_length(domain) BETWEEN 1 AND 253),
    token      TEXT NOT NULL CHECK (char_length(token) = 32),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

-- One product may own a given domain. Another product cannot claim it.
CREATE UNIQUE INDEX product_sources_domain_ref_uidx
    ON product_sources (lower(external_ref))
    WHERE kind = 'domain';
