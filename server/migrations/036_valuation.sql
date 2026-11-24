-- Valuation tool: tunable model coefficients and captured leads.
-- Empty object = use the defaults compiled into internal/valuation.
INSERT INTO platform_settings (key, value) VALUES ('valuation_model', '{}')
ON CONFLICT (key) DO NOTHING;

CREATE TABLE valuation_leads (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email             TEXT NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
    inputs            JSONB NOT NULL,
    result            JSONB NOT NULL,
    consent_marketing BOOLEAN NOT NULL DEFAULT false,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    converted_user_id UUID REFERENCES users (id) ON DELETE SET NULL
);
CREATE INDEX valuation_leads_created_idx ON valuation_leads (created_at DESC);
CREATE INDEX valuation_leads_email_idx ON valuation_leads (lower(email));
