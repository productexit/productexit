-- Background checks are paid by the person who takes one.
--
-- Checkr bills Product Exit for every report, so a check now needs a
-- `background_check` purchase (service/background_check_payment.go) unless
-- platform_settings.background_check_requires_payment is false. The catalog
-- row is unsynced until an admin saves it to Stripe, so checks can't be
-- started or bought before then.
INSERT INTO billing_products (key, name, description, kind, amount_cents, currency, metadata) VALUES
    ('background_check', 'Background check', 'One Checkr background check for the green check on your profile.',
     'one_time', 4900, 'usd', '{"subject": "user"}')
ON CONFLICT (key) DO NOTHING;

INSERT INTO platform_settings (key, value) VALUES ('background_check_requires_payment', 'true')
ON CONFLICT (key) DO NOTHING;

-- The purchase that paid for the current invitation. An invitation that ends
-- without a report can be reopened on it.
ALTER TABLE users ADD COLUMN IF NOT EXISTS background_check_entitlement_id UUID REFERENCES entitlements (id) ON DELETE SET NULL;

-- The fees page gets a "Background check" section filled by
-- {{background_check_price}}, and the "What is free" list no longer says checks
-- are free. Same rules as 079: an UNPUBLISHED draft, replacing a draft an
-- earlier migration loaded and leaving an admin's own draft alone.
INSERT INTO legal_documents (kind, version, body_markdown, effective_at, requires_reacceptance)
SELECT 'fees',
       (SELECT COALESCE(max(version), 0) + 1 FROM legal_documents WHERE kind = 'fees'),
       $md$# Fees

This page lists what Product Exit charges. The rates, prices and limits on it are filled in from the platform's live settings and price catalog each time it is shown.

## What is free

- Creating an account, and browsing and searching the marketplace.
- The valuation calculator, and the estimate it can email to you.
- Listing a product on the Basic plan. A success fee applies if it sells.
- Making offers, counter-offers and bids.
- The free buyer plan.
- Product Exit does not charge you a separate fee to verify your identity.

## Success fee

- **Success fee:** {{success_fee_percent}} of the sale price, charged to the seller when a deal completes.
- It is added to the Escrow.com transaction as a broker fee that the seller pays out of the sale. If a deal is cancelled or the payment goes back to the buyer, the deal has not completed.
- The rate is fixed on each deal when the deal opens. A paid listing plan can set a different rate (see below). A listing in a managed sale can have its own rate, which replaces the plan's rate.
- The same applies to deals from accepted offers and from auctions, and to asset sales and share sales.
- The fee is calculated on the agreed sale price. We do not currently charge a success fee on amounts paid later under an earnout.
- {{seller_note_fee}}{{broker_fee_invoice}}

## Escrow.com's fee

- **Escrow.com fee:** paid by {{escrow_fee_payer}}. This is Escrow.com's own charge, separate from our success fee. Escrow.com sets the amount.

## Listing plans

You choose a plan when you publish a draft listing. Basic is free. Plus and Premium are paid once, for one listing.

{{listing_plans}}

About plan purchases:

- When your payment for a plan is confirmed, we publish the draft you paid for, or send it to review if review is required. If it cannot be published at that point, we keep the payment against that product, email you the reason, and you can publish once it is fixed.
- One purchase pays for one listing. A relisted auction is a new listing and needs a new purchase.
- **Refunds:** a plan payment is not refunded after the listing is published, unless we remove the listing because of a fault on our side.

## Featured placements

A featured placement shows a published listing in a labelled featured area. It is paid once, per listing, for a set number of days.

{{featured_placements}}

About placements:

- The featured area shows a limited number of listings at a time and rotates between those eligible, so a placement is not shown on every visit.
- A new placement starts after any you have already bought, and not before the listing is visible to everyone.
- A listing is shown there only while it is published. The paid days keep running if it goes under offer, is withdrawn or is removed.
- Featuring does not change the order of search results.
{{referral_perk}}

## Pro buyer membership

Pro is an optional subscription for buyers.

{{buyer_pro_plans}}

Pro includes:

{{early_access_benefit}}
- Unlimited saved searches (the free plan allows {{free_saved_search_limit}}) and an unlimited watchlist (the free plan allows {{free_watchlist_limit}} listings).
- Instant search alerts, as well as daily and weekly ones.
- The full history of a listing's monthly revenue figures, and CSV export of those figures, where you are allowed to see the financials.
- A "Pro buyer" badge that sellers can see.

About subscriptions:

- A subscription renews automatically at the end of each billing period until it is cancelled.
- You can manage or cancel it from your billing page, which opens Stripe's customer portal. If it is cancelled at the end of the period, Pro lasts until then. If it is ended immediately, Pro ends then.
- A change to a listed price applies to new purchases. It does not by itself change the price of a subscription that is already running.
- {{billing_grace}}
- **Deleting your account does not cancel a subscription.** Cancel it from your billing page first.

## Team seats

A Pro buyer can share the membership with the people they buy with, as a team, from the Team page of their account.

{{team_seats}}

About team seats:

- Each covered member gets the Pro benefits on their own account. Offers, NDAs, watchlists and saved searches stay with each person, and members never see the owner's billing.
- Extra seats add to the owner's own Pro membership. They can be bought only while it is active, and give no benefits while it is not.
- An open invitation holds a seat until it is accepted, revoked or expires after 7 days.
- If a team has more members than seats, for example after extra seats end, the members who joined last lose the benefits first.
- Extra seats sold as a subscription renew and are cancelled like Pro, from your billing page.

## Valuation report

A detailed estimate for one of your products, made from its recorded figures the first time you open it and not updated afterwards. It is an estimate, not an appraisal or financial advice. A listing on the Plus or Premium plan includes it while the listing is on that plan.

{{valuation_report_price}}

## Assisted due diligence

A Product Exit reviewer looks through the data room for a deal in due diligence and sends the buyer a report.

{{dd_review_price}}

About the review:

- You can buy it while you are the buyer on a deal in due diligence. The seller must agree before the reviewer can open the data room.
- One purchase covers one review request. It is used up when you make the request, and cancelling the request does not restore it automatically.

## Background check

An optional background check by Checkr. When Checkr reports a clear result, a green check appears on your profile. Checkr collects your consent and personal details on its own site.

{{background_check_price}}

About the check:

- One purchase covers one check. It is used up when Checkr's invitation is created. If the invitation expires or is cancelled before you finish it, you can start again without paying again.
- A result that is not clear is not refunded, and another check is a new purchase.

{{other_products}}## Managed sales

If your listing's asking price is {{managed_sale_min}} or more, you can ask us about a managed sale. Sending the request is free. A managed listing can have its own success fee, set by Product Exit, in place of the standard or plan rate.

## Referral program

{{referral_program}}

## Paying for plans and add-ons

- Listing plans, featured placements, Pro and add-ons are paid through Stripe Checkout, in the currency shown next to the price. They are switched on when Stripe confirms the payment.
- If a payment is refunded in full, what it bought ends. A partial refund does not end it.
- Apart from the plan rule above, there is no automatic or self-service refund. Contact support@productexit.com about a payment. Nothing on this page limits any right you have under the law.

## Tax

{{tax_treatment}}
$md$,
       now() + interval '30 days',
       false
ON CONFLICT (kind) WHERE published_at IS NULL
DO UPDATE SET body_markdown = EXCLUDED.body_markdown,
              effective_at = EXCLUDED.effective_at,
              requires_reacceptance = false
        WHERE legal_documents.created_by IS NULL;
