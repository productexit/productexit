-- Epic 32 review fixes for the social poster (service/social.go).
--
-- No row lock is held across a network call any more. A worker leases a row
-- (lease_until, taken FOR UPDATE SKIP LOCKED in a short statement), calls the
-- network with no transaction open, and saves the result in another short
-- statement.
--
-- Posting is at most once. Before a publish call the worker stores a fresh
-- publish_attempt_id (and publish_started_at); the result is saved only while
-- that attempt id still matches. A row found with an attempt still set after
-- its lease ran out (the worker crashed, or its save was lost), or whose call
-- ended without a clear answer from the network (a timeout, a gateway error),
-- may be live on the network, so it is never posted again by itself: it
-- becomes failed with in_doubt_at set, shown on /admin/social, and only
-- staff's Retry (after checking the page) posts it again. A late save from
-- the attempt still resolves it to posted.
ALTER TABLE social_posts
    ADD COLUMN lease_until        TIMESTAMPTZ,
    ADD COLUMN publish_attempt_id UUID,
    ADD COLUMN publish_started_at TIMESTAMPTZ,
    ADD COLUMN in_doubt_at        TIMESTAMPTZ;

-- Live posts are re-compared with the listing for a tightened mask or a
-- withdrawn revenue claim; next_attempt_at now also backs off a failed
-- comparison, so the index covers live posts.
DROP INDEX social_posts_due_idx;
CREATE INDEX social_posts_due_idx ON social_posts (next_attempt_at)
    WHERE status IN ('pending', 'posted');
