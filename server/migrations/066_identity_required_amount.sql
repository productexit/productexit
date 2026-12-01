-- F-11: bidder commitment. A bid, offer or accepted counter at or above this
-- USD amount (in cents) needs a verified identity. 0 turns the gate off.
INSERT INTO platform_settings (key, value) VALUES ('identity_required_amount_cents', '1000000')
ON CONFLICT (key) DO NOTHING;
