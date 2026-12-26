-- Security review: Escrow.com transactions that no longer match their deal, and
-- card chargebacks (service/escrow.go, service/billing_disputes.go).

ALTER TABLE staff_tasks DROP CONSTRAINT staff_tasks_kind_check;
ALTER TABLE staff_tasks ADD CONSTRAINT staff_tasks_kind_check
    CHECK (kind IN ('review_call', 'boost_pause', 'boost_resume', 'boost_stop', 'boost_refund',
                    'boost_launch_failed', 'boost_meta_rejected', 'boost_review',
                    'escrow_mismatch', 'payment_dispute'));

-- The Stripe dispute that a payment is, or was, under. An entitlement carries it
-- only while the dispute is what revoked it, so winning the dispute gives it back.
ALTER TABLE billing_purchases ADD COLUMN dispute_id TEXT NOT NULL DEFAULT '';
ALTER TABLE entitlements ADD COLUMN dispute_id TEXT NOT NULL DEFAULT '';
-- A lost dispute ends the right, so Stripe has to stop charging for it.
ALTER TABLE entitlements ADD COLUMN cancel_subscription BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX entitlements_dispute_idx ON entitlements (dispute_id) WHERE dispute_id <> '';
