-- Dated ECB reference rates, so revenue imports can convert each historical month
-- at that month's end instead of today's rate. fx_rates keeps only the latest day.
-- FXService appends one row per currency per feed day. Quoted against the euro.
CREATE TABLE fx_rate_history (
    quote        CHAR(3)        NOT NULL CHECK (quote ~ '^[A-Z]{3}$'),
    as_of        DATE           NOT NULL,
    rate_numeric NUMERIC(20,10) NOT NULL CHECK (rate_numeric > 0),
    PRIMARY KEY (quote, as_of)
);

INSERT INTO fx_rate_history (quote, as_of, rate_numeric)
SELECT quote, as_of, rate_numeric FROM fx_rates WHERE base = 'EUR'
ON CONFLICT DO NOTHING;
