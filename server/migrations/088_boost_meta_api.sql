-- Epic 32 phase C: boosts run through the Meta Marketing API
-- (service/boosts_meta.go). Meta's object ids and statuses live in
-- boost_campaigns.external; these columns schedule the launcher and syncer.

-- A worker that is talking to Meta about a boost holds it until this time
-- (claimed with FOR UPDATE SKIP LOCKED, then released), so the launcher and
-- syncer, on any instance, never act on the same boost at once and no database
-- transaction stays open across an API call.
ALTER TABLE boost_campaigns ADD COLUMN meta_lease_until TIMESTAMPTZ;
-- The launcher's next attempt after a failure or a rate limit (backoff).
ALTER TABLE boost_campaigns ADD COLUMN meta_next_at TIMESTAMPTZ;
-- Failed launch attempts in a row (rate limits don't count).
ALTER TABLE boost_campaigns ADD COLUMN meta_attempts INT NOT NULL DEFAULT 0 CHECK (meta_attempts >= 0);
-- The last API error, redacted (Meta's message, never a token).
ALTER TABLE boost_campaigns ADD COLUMN meta_error TEXT NOT NULL DEFAULT '' CHECK (char_length(meta_error) <= 500);
-- Set when the launcher gave up after repeated failures; staff retry it.
ALTER TABLE boost_campaigns ADD COLUMN meta_gave_up_at TIMESTAMPTZ;
-- Set once the syncer's last pull after the end is in (ended + 3 days): the
-- totals are final, and the results email and the reach refund may go out.
ALTER TABLE boost_campaigns ADD COLUMN stats_frozen_at TIMESTAMPTZ;

CREATE INDEX boost_campaigns_meta_idx ON boost_campaigns (status, meta_next_at) WHERE fulfilment = 'meta_api' OR status = 'approved';

-- Staff tasks phase C opens: a launch that keeps failing, and an ad Meta disapproved.
ALTER TABLE staff_tasks DROP CONSTRAINT staff_tasks_kind_check;
ALTER TABLE staff_tasks ADD CONSTRAINT staff_tasks_kind_check
    CHECK (kind IN ('review_call', 'boost_pause', 'boost_resume', 'boost_stop', 'boost_refund',
                    'boost_launch_failed', 'boost_meta_rejected'));

-- Interest names from boost_targeting resolved to Meta ids, cached by the
-- launcher: {"<name>": {"id": "...", "name": "...", "resolvedAt": "..."}}.
INSERT INTO platform_settings (key, value) VALUES ('boost_interest_ids', '{}')
ON CONFLICT (key) DO NOTHING;
