-- Epic 32 review fixes (service/boosts.go).

-- A boost paid for a product deleted before the payment arrived has no
-- listing to hang its refund task on: the task names the seller instead.
ALTER TABLE staff_tasks ALTER COLUMN listing_id DROP NOT NULL;
ALTER TABLE staff_tasks ADD COLUMN user_id UUID REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE staff_tasks ADD CONSTRAINT staff_tasks_subject_check CHECK (listing_id IS NOT NULL OR user_id IS NOT NULL);

-- boost_review: a boost paused for a new ad after the NDA mask changed waits
-- for staff to review the new one.
ALTER TABLE staff_tasks DROP CONSTRAINT staff_tasks_kind_check;
ALTER TABLE staff_tasks ADD CONSTRAINT staff_tasks_kind_check
    CHECK (kind IN ('review_call', 'boost_pause', 'boost_resume', 'boost_stop', 'boost_refund',
                    'boost_launch_failed', 'boost_meta_rejected', 'boost_review'));

-- A refund is outstanding while refund_cents (the total due) is above what
-- Stripe reports refunded; a partial refund no longer hides the rest.
DROP INDEX boost_campaigns_refund_idx;
CREATE INDEX boost_campaigns_refund_idx ON boost_campaigns (refund_flagged_at)
    WHERE refund_flagged_at IS NOT NULL AND refund_cents > refund_issued_cents;
