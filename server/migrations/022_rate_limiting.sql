-- Rate limiting shared by every API instance (fixed windows), and the
-- login-lockout email. UNLOGGED: losing counters in a crash only resets limits.

CREATE UNLOGGED TABLE rate_limits (
    key          TEXT NOT NULL,
    window_start TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    count        INT NOT NULL DEFAULT 0,
    PRIMARY KEY (key, window_start)
);

CREATE INDEX rate_limits_expires_idx ON rate_limits (expires_at);

-- Overrides for the default limits, e.g. {"login_ip": {"limit": 20, "windowSeconds": 900}}.
INSERT INTO platform_settings (key, value) VALUES ('rate_limits', '{}')
ON CONFLICT (key) DO NOTHING;

-- Failed-login lookups are per email over a short window.
CREATE INDEX audit_log_login_failed_idx ON audit_log (entity_id, created_at DESC) WHERE action = 'login_failed';
