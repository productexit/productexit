-- Success fee: 5% → 1.5%, still paid by the seller, matching the seller's
-- share on TrustMRR (docs/go-to-market/sellers.md). There is no buyer fee.
--
-- Only the shipped defaults are changed, so a rate an admin already set in the
-- portal is kept. The fees page reads these settings when it renders, so it
-- needs no new legal version.
UPDATE platform_settings
   SET value = '150', updated_at = now()
 WHERE key = 'success_fee_bps' AND value = '500'::jsonb;

-- Premium's 3.5% would now be above the standard rate, so Premium no longer
-- sets its own fee. It keeps the homepage days and the review call.
UPDATE platform_settings
   SET value = value #- '{premium,feeBps}', updated_at = now()
 WHERE key = 'listing_plans' AND value #> '{premium,feeBps}' = '350'::jsonb;

-- Listings snapshot their plan's fee when the plan is granted. Clear any that
-- is now above the standard rate, so they pay the standard one. Deals keep the
-- rate recorded when they opened (Terms: the rate is fixed when a deal opens).
UPDATE listings
   SET plan_fee_bps = NULL
 WHERE plan_fee_bps IS NOT NULL
   AND plan_fee_bps >= (SELECT (value)::int FROM platform_settings WHERE key = 'success_fee_bps');
