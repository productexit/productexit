-- Development seed: demo marketplace, studio and deal data. Idempotent (fixed
-- IDs; re-running converges rows to these values). Dates are relative to now.
-- Run with `make seed`; never run in production.
--
-- Users are inserted by cmd/seed before this file runs:
--   Priya N.  (seller) 00000000-0000-4000-8000-00000000d3e0  — owns ShipLog, Formwell and the Studio demo products
--   Marcus R. (buyer)  00000000-0000-4000-8000-00000000d3e1  — buyer on the ShipLog deal
--   Sam K.    (seller) 00000000-0000-4000-8000-00000000d3e2  — owns the other marketplace listings
--   Jordan T. (buyer)  00000000-0000-4000-8000-00000000d3e3  — a second offer on Formwell

-- ---------------------------------------------------------------- products
INSERT INTO products (id, owner_id, name, tagline, description, category, billing_model, stage, tech_stack, website_url, started_on, runbook) VALUES
    ('10000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-00000000d3e0', 'ShipLog',
     'Embeddable changelog and release-notes widget for SaaS teams.',
     'ShipLog lets product teams publish release notes once and show them everywhere: an in-app widget, a hosted changelog page and an email digest. Customers install a single script tag. Most signups come from the free plan''s "Powered by ShipLog" link, with no paid acquisition to date.',
     'developer_tools', 'subscription', 'post_revenue', '{Next.js,Postgres}', 'https://shiplog.app', current_date - interval '14 months',
     'Deploys run from main via Vercel. Billing is Stripe Billing; support is a shared inbox.'),
    ('10000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-00000000d3e0', 'Formwell',
     'HIPAA-ready intake form builder for small clinics.',
     'Formwell gives small clinics HIPAA-ready intake forms with e-signatures, embedded on their own site. A clinic pastes one script tag, picks the forms it needs, and stores signed PDFs in its own record system. Most clinics find it from a post in a practice-management forum.',
     'healthcare', 'subscription', 'post_revenue', '{Rails,Postgres}', 'https://formwell.health', current_date - interval '22 months', 'Heroku pipeline; see docs/runbook.md.'),
    ('10000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-00000000d3e2', 'Queuebird',
     'A clean dashboard for Node background jobs and retries.',
     'Queuebird is a hosted dashboard for Node background jobs. A team points it at a BullMQ queue and gets a timeline of failures, one-click retries, and a dead-letter inbox, instead of tailing logs. The repo has been public for six months. There is no paid plan yet: the waitlist is 1,200 people and the GitHub repo has 840 stars, mostly from posts on the BullMQ discussion board.',
     'developer_tools', 'usage_based', 'pre_revenue', '{TypeScript,Redis}', 'https://queuebird.dev', current_date - interval '6 months',
     'Single Node service on Fly.io. Redis is Upstash. The marketing site is the same repo, deployed from main.'),
    ('10000000-0000-4000-8000-000000000004', '00000000-0000-4000-8000-00000000d3e2', 'InvoiceKite',
     'VAT-compliant invoicing for freelancers across the EU.',
     'InvoiceKite creates VAT-compliant invoices for freelancers who bill clients in more than one EU country. It checks a VAT ID, applies the rate for that country, and sends a PDF from the freelancer''s own domain. 97 freelancers pay monthly, almost all from organic search for "EU invoice VAT".',
     'finance', 'subscription', 'post_revenue', '{Django,Stripe}', 'https://invoicekite.eu', current_date - interval '9 months',
     'Django on Render. Stripe Billing. VAT rate tables are a checked-in JSON file, updated each quarter.'),
    ('10000000-0000-4000-8000-000000000005', '00000000-0000-4000-8000-00000000d3e2', 'PagePulse',
     'Hosted uptime monitoring and public status pages.',
     'PagePulse is hosted uptime monitoring with a public status page. A check runs every minute from three regions, and the status page is one link a team can give its customers. It is pre-revenue: 340 teams are in the beta and they have already configured 2,900 monitors.',
     'developer_tools', 'usage_based', 'pre_revenue', '{Go,SQLite}', 'https://pagepulse.dev', current_date - interval '4 months',
     'One Go binary per region on Fly.io. Checks are stored in SQLite and replicated to the status-page host.'),
    ('10000000-0000-4000-8000-000000000006', '00000000-0000-4000-8000-00000000d3e2', 'Tallyroom',
     'Shared expense tracking and approvals for small teams.',
     'Tallyroom is shared expense tracking for teams of about ten. Someone snaps a receipt, the app reads the total, and a manager approves it before the monthly export to the accountant. 58 teams pay per seat. Most arrived from a listing in a bookkeeping newsletter.',
     'finance', 'seat_based', 'post_revenue', '{Laravel,MySQL}', 'https://tallyroom.app', current_date - interval '11 months',
     'Laravel on Forge. MySQL on the same VPS. Receipt OCR is a single OpenAI call; the prompt lives in the repo.'),
    ('10000000-0000-4000-8000-000000000007', '00000000-0000-4000-8000-00000000d3e2', 'Promptdesk',
     'Shared prompt library and eval runs for support teams.',
     'Promptdesk is a shared prompt library for support teams. Agents pick a reviewed prompt, the run is logged, and a lead can see which prompts actually resolve tickets. 64 seats are billed. The seller reports revenue directly; there is no Stripe connection yet.',
     'productivity', 'seat_based', 'post_revenue', '{Swift,Supabase}', 'https://promptdesk.app', current_date - interval '7 months',
     'SwiftUI client plus a Supabase project. Auth, storage, and the prompt table all live in that one project.'),
    -- Studio-only products for Priya (not listed).
    ('10000000-0000-4000-8000-000000000011', '00000000-0000-4000-8000-00000000d3e0', 'Tidepool',
     'Hosted feature flags for small teams.', '',
     'developer_tools', 'subscription', 'building', '{Go,Postgres}', NULL, current_date - interval '2 months', ''),
    ('10000000-0000-4000-8000-000000000012', '00000000-0000-4000-8000-00000000d3e0', 'Lintly',
     'PR review bot for Terraform changes.', '',
     'developer_tools', 'seat_based', 'pre_revenue', '{TypeScript}', NULL, current_date - interval '3 months',
     'Runs as a GitHub App on Fly.io.'),
    ('10000000-0000-4000-8000-000000000013', '00000000-0000-4000-8000-00000000d3e0', 'Snapcron',
     'Cron monitoring with Slack alerts.', '',
     'developer_tools', 'subscription', 'post_revenue', '{Go,Postgres}', 'https://snapcron.dev', current_date - interval '10 months',
     'Single Go binary on Fly.io; Postgres on Neon; billing via Stripe.')
ON CONFLICT (id) DO UPDATE SET owner_id = EXCLUDED.owner_id, name = EXCLUDED.name,
    tagline = EXCLUDED.tagline, description = EXCLUDED.description, runbook = EXCLUDED.runbook,
    stage = EXCLUDED.stage, category = EXCLUDED.category, billing_model = EXCLUDED.billing_model,
    tech_stack = EXCLUDED.tech_stack, website_url = EXCLUDED.website_url;

-- Public listing URLs use the first eight hex digits of the listing id
-- (/listings/<slug>-<shortId>). Those digits have to be unique: the lookup
-- takes the oldest row in that range, so a shared prefix shows one listing
-- for every URL. Queuebird keeps 20000000-…-0003, which is the short id
-- already used in dev (queuebird-20000000). Every other demo listing puts
-- its number in those first eight digits: row 105 → 20000105-…-000000000105.
CREATE OR REPLACE FUNCTION pg_temp.seed_listing_id(n int) RETURNS uuid
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN n = 3 THEN '20000000-0000-4000-8000-000000000003'::uuid
                ELSE ('2000' || lpad(n::text, 4, '0') || '-0000-4000-8000-' || lpad(n::text, 12, '0'))::uuid
           END
$$;

-- Move listings that were inserted with the old shared prefix. Foreign keys
-- to listings are briefly ON UPDATE CASCADE so offers, deals, and bids follow.
DO $remap$
DECLARE
    fk record;
    r record;
    n int;
    new_id uuid;
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM listings
        WHERE id::text LIKE '20000000-0000-4000-8000-%'
          AND id <> '20000000-0000-4000-8000-000000000003'
    ) THEN
        RETURN;
    END IF;

    CREATE TEMP TABLE seed_fk_defs (tbl regclass, name text, def text) ON COMMIT DROP;
    INSERT INTO seed_fk_defs
    SELECT conrelid::regclass, conname, pg_get_constraintdef(oid)
    FROM pg_constraint
    WHERE confrelid = 'listings'::regclass AND contype = 'f';

    FOR fk IN SELECT * FROM seed_fk_defs LOOP
        EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', fk.tbl, fk.name);
        EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I %s ON UPDATE CASCADE', fk.tbl, fk.name, fk.def);
    END LOOP;

    FOR r IN SELECT id FROM listings WHERE id::text LIKE '20000000-0000-4000-8000-%' ORDER BY id LOOP
        n := right(r.id::text, 12)::int;
        new_id := pg_temp.seed_listing_id(n);
        IF r.id <> new_id THEN
            UPDATE listings SET id = new_id WHERE id = r.id;
        END IF;
    END LOOP;

    FOR fk IN SELECT * FROM seed_fk_defs LOOP
        EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', fk.tbl, fk.name);
        EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I %s', fk.tbl, fk.name, fk.def);
    END LOOP;
END
$remap$;

-- ---------------------------------------------------------------- listings
INSERT INTO listings (id, product_id, status, asking_price_cents, published_at, sale_reason, support_days, non_compete_months, price_confirmed_at) VALUES
    (pg_temp.seed_listing_id(1), '10000000-0000-4000-8000-000000000001', 'under_offer',  6400000, now() - interval '6 days',
     'I built ShipLog as a side project and it''s outgrown the evenings I can give it. I''d like it to go to someone who will build the integrations customers keep asking for.',
     30, 12, now() - interval '7 days'),
    (pg_temp.seed_listing_id(2), '10000000-0000-4000-8000-000000000002', 'published', 15000000, now() - interval '8 days',
     'I''m going back to full-time clinical work.', 14, 12, now() - interval '9 days'),
    (pg_temp.seed_listing_id(3), '10000000-0000-4000-8000-000000000003', 'published',  1250000, now() - interval '10 days',
     'I am starting a full-time role and will not be able to ship the hosted version. The code, the queuebird.dev domain, and the waitlist are ready for someone who wants a developer tool that already has an audience.',
     30, 12, now() - interval '11 days'),
    (pg_temp.seed_listing_id(4), '10000000-0000-4000-8000-000000000004', 'published',  2200000, now() - interval '12 days',
     'I built InvoiceKite to scratch my own itch as a freelancer. It now needs an owner who will keep the VAT tables current.',
     30, 12, now() - interval '13 days'),
    (pg_temp.seed_listing_id(5), '10000000-0000-4000-8000-000000000005', 'published',   800000, now() - interval '15 days',
     'The beta proved the demand. I would rather hand PagePulse to someone who wants to charge for it than leave it free forever.',
     14, 12, now() - interval '16 days'),
    (pg_temp.seed_listing_id(6), '10000000-0000-4000-8000-000000000006', 'published',  3800000, now() - interval '20 days',
     'I am focusing on one product. Tallyroom runs itself; support is a few emails a week.',
     30, 12, now() - interval '21 days'),
    (pg_temp.seed_listing_id(7), '10000000-0000-4000-8000-000000000007', 'published',  1500000, now() - interval '25 days',
     'Support teams were not the market I wanted to spend the next five years on. The product is profitable and low-touch.',
     14, 6, now() - interval '26 days'),
    -- Snapcron's draft: price set but not confirmed, copy and terms not written (3/6 ready).
    (pg_temp.seed_listing_id(13), '10000000-0000-4000-8000-000000000013', 'draft',       900000, NULL, '', NULL, NULL, NULL)
ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status, sale_reason = EXCLUDED.sale_reason,
    support_days = EXCLUDED.support_days, non_compete_months = EXCLUDED.non_compete_months,
    price_confirmed_at = EXCLUDED.price_confirmed_at;

INSERT INTO listing_inclusions (listing_id, label, position)
SELECT pg_temp.seed_listing_id(1), v.label, v.pos
FROM (VALUES ('Full source code (GitHub repo + history)', 0), ('shiplog.app domain and DNS', 1),
             ('Stripe account with 186 active subscriptions', 2), ('Vercel and Neon projects', 3),
             ('Customer list and email audience (2,300 contacts)', 4), ('Brand assets, Figma files and docs', 5),
             ('Runbook for deploys, billing and support', 6), ('30 days of seller support after close', 7)) AS v (label, pos)
WHERE NOT EXISTS (SELECT 1 FROM listing_inclusions WHERE listing_id = pg_temp.seed_listing_id(1));

INSERT INTO listing_inclusions (listing_id, label, position)
SELECT pg_temp.seed_listing_id(v.n), v.label, v.pos
FROM (VALUES
    (2, 'Full source code (GitHub repo + history)', 0),
    (2, 'formwell.health domain and DNS', 1),
    (2, 'Stripe account with 41 clinic subscriptions', 2),
    (2, 'Heroku app and Postgres database', 3),
    (2, '14 days of seller support after close', 4),
    (3, 'Full source code (GitHub repo + history)', 0),
    (3, 'queuebird.dev domain and DNS', 1),
    (3, 'Waitlist of 1,200 emails', 2),
    (3, 'Fly.io app and Upstash Redis', 3),
    (3, 'Brand assets and docs', 4),
    (3, '30 days of seller support after close', 5),
    (4, 'Full source code (GitHub repo + history)', 0),
    (4, 'invoicekite.eu domain and DNS', 1),
    (4, 'Stripe account with 97 subscriptions', 2),
    (4, 'VAT rate tables for EU countries', 3),
    (4, '30 days of seller support after close', 4),
    (5, 'Full source code (GitHub repo + history)', 0),
    (5, 'pagepulse.dev domain and DNS', 1),
    (5, 'Beta accounts (340 teams)', 2),
    (5, 'Check runners in three regions', 3),
    (6, 'Full source code (GitHub repo + history)', 0),
    (6, 'tallyroom.app domain and DNS', 1),
    (6, 'Paddle account with 58 teams', 2),
    (6, 'Forge server and MySQL database', 3),
    (6, '30 days of seller support after close', 4),
    (7, 'Full source code (GitHub repo + history)', 0),
    (7, 'promptdesk.app domain and DNS', 1),
    (7, 'Supabase project with 64 seats', 2),
    (7, 'Prompt library and eval history', 3)
) AS v (n, label, pos)
WHERE NOT EXISTS (SELECT 1 FROM listing_inclusions li WHERE li.listing_id = pg_temp.seed_listing_id(v.n));

-- ---------------------------------------------------------------- metrics
-- ShipLog: 12 months of Stripe-verified MRR (oldest first).
INSERT INTO product_metrics (product_id, period, mrr_cents, revenue_cents, paying_customers, source)
SELECT '10000000-0000-4000-8000-000000000001',
       (date_trunc('month', current_date) - make_interval(months => 12 - m.n))::date,
       m.mrr, m.mrr, m.customers, 'stripe'
FROM (VALUES (1, 62000, 58), (2, 71000, 66), (3, 79000, 73), (4, 88000, 81),
             (5, 100000, 90), (6, 110000, 99), (7, 130000, 115), (8, 140000, 124),
             (9, 160000, 140), (10, 180000, 158), (11, 200000, 174), (12, 214000, 186)) AS m (n, mrr, customers)
ON CONFLICT DO NOTHING;
UPDATE product_metrics SET churn_bps = 310, nrr_bps = 10400
WHERE product_id = '10000000-0000-4000-8000-000000000001' AND period = date_trunc('month', current_date)::date;

INSERT INTO product_metrics (product_id, period, mrr_cents, revenue_cents, paying_customers, source)
SELECT p.id::uuid, date_trunc('month', current_date)::date, p.mrr, p.mrr, p.customers, p.source
FROM (VALUES ('10000000-0000-4000-8000-000000000002', 480000, 41, 'stripe'),
             ('10000000-0000-4000-8000-000000000004',  86000, 97, 'stripe'),
             ('10000000-0000-4000-8000-000000000006', 132000, 58, 'paddle'),
             ('10000000-0000-4000-8000-000000000007',  54000, 64, 'self_reported'),
             ('10000000-0000-4000-8000-000000000013',  31000, 38, 'stripe')) AS p (id, mrr, customers, source)
ON CONFLICT DO NOTHING;

INSERT INTO traction_signals (product_id, label, value, position) VALUES
    ('10000000-0000-4000-8000-000000000003', 'Waitlist', 1200, 0),
    ('10000000-0000-4000-8000-000000000003', 'Stars', 840, 1),
    ('10000000-0000-4000-8000-000000000005', 'Beta users', 340, 0),
    ('10000000-0000-4000-8000-000000000005', 'Monitors', 2900, 1),
    ('10000000-0000-4000-8000-000000000012', 'Waitlist', 420, 0)
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------- verification
INSERT INTO product_verifications (product_id, kind, status, detail, verified_at) VALUES
    ('10000000-0000-4000-8000-000000000001', 'revenue',   'passed', 'Read-only Stripe connection', now() - interval '2 hours'),
    ('10000000-0000-4000-8000-000000000001', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '5 days'),
    ('10000000-0000-4000-8000-000000000001', 'domain',    'passed', 'DNS TXT record', now() - interval '6 days'),
    ('10000000-0000-4000-8000-000000000002', 'revenue',   'passed', 'Read-only Stripe connection', now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000003', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '9 days'),
    ('10000000-0000-4000-8000-000000000004', 'revenue',   'passed', 'Read-only Stripe connection', now() - interval '3 hours'),
    ('10000000-0000-4000-8000-000000000006', 'revenue',   'passed', 'Read-only Paddle connection', now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000006', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '18 days'),
    ('10000000-0000-4000-8000-000000000011', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '3 days'),
    ('10000000-0000-4000-8000-000000000012', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '4 days'),
    ('10000000-0000-4000-8000-000000000013', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '2 days'),
    ('10000000-0000-4000-8000-000000000013', 'revenue',   'passed', 'Read-only Stripe connection', now() - interval '4 hours'),
    ('10000000-0000-4000-8000-000000000013', 'domain',    'passed', 'DNS TXT record', now() - interval '2 days'),
    ('10000000-0000-4000-8000-000000000002', 'domain',    'passed', 'DNS TXT record', now() - interval '8 days'),
    ('10000000-0000-4000-8000-000000000003', 'domain',    'passed', 'DNS TXT record', now() - interval '9 days'),
    ('10000000-0000-4000-8000-000000000004', 'domain',    'passed', 'DNS TXT record', now() - interval '11 days'),
    ('10000000-0000-4000-8000-000000000004', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '11 days'),
    ('10000000-0000-4000-8000-000000000005', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '14 days'),
    ('10000000-0000-4000-8000-000000000005', 'domain',    'passed', 'DNS TXT record', now() - interval '14 days'),
    ('10000000-0000-4000-8000-000000000006', 'domain',    'passed', 'DNS TXT record', now() - interval '18 days'),
    ('10000000-0000-4000-8000-000000000007', 'code_scan', 'passed', 'No secrets in history, licenses OK', now() - interval '20 days')
ON CONFLICT DO NOTHING;

INSERT INTO product_sources (product_id, kind, external_ref, commit_count, test_coverage_bps, last_synced_at) VALUES
    ('10000000-0000-4000-8000-000000000001', 'github', 'shiplog/app', 1940, 7100, now() - interval '2 hours'),
    ('10000000-0000-4000-8000-000000000001', 'stripe', 'Revenue, subscriptions', NULL, NULL, now() - interval '2 hours'),
    ('10000000-0000-4000-8000-000000000001', 'domain', 'shiplog.app', NULL, NULL, now() - interval '6 days'),
    ('10000000-0000-4000-8000-000000000002', 'github', 'formwell/web', 3120, 6400, now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000002', 'stripe', 'Revenue, subscriptions', NULL, NULL, now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000011', 'github', 'tidepool/app', 212, NULL, now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000012', 'github', 'lintly/bot', 388, 5200, now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000013', 'github', 'snapcron/app', 418, 6800, now() - interval '3 hours'),
    ('10000000-0000-4000-8000-000000000013', 'stripe', 'Revenue, subscriptions', NULL, NULL, now() - interval '4 hours'),
    ('10000000-0000-4000-8000-000000000013', 'domain', 'snapcron.dev', NULL, NULL, now() - interval '2 days'),
    ('10000000-0000-4000-8000-000000000002', 'domain', 'formwell.health', NULL, NULL, now() - interval '8 days'),
    ('10000000-0000-4000-8000-000000000003', 'github', 'queuebird/queuebird', 640, 6200, now() - interval '5 hours'),
    ('10000000-0000-4000-8000-000000000003', 'domain', 'queuebird.dev', NULL, NULL, now() - interval '9 days'),
    ('10000000-0000-4000-8000-000000000004', 'github', 'invoicekite/app', 980, 7100, now() - interval '6 hours'),
    ('10000000-0000-4000-8000-000000000004', 'stripe', 'Revenue, subscriptions', NULL, NULL, now() - interval '3 hours'),
    ('10000000-0000-4000-8000-000000000004', 'domain', 'invoicekite.eu', NULL, NULL, now() - interval '11 days'),
    ('10000000-0000-4000-8000-000000000005', 'github', 'pagepulse/pagepulse', 410, 5800, now() - interval '8 hours'),
    ('10000000-0000-4000-8000-000000000005', 'domain', 'pagepulse.dev', NULL, NULL, now() - interval '14 days'),
    ('10000000-0000-4000-8000-000000000006', 'github', 'tallyroom/web', 1260, 5400, now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000006', 'paddle', 'Revenue, subscriptions', NULL, NULL, now() - interval '1 day'),
    ('10000000-0000-4000-8000-000000000006', 'domain', 'tallyroom.app', NULL, NULL, now() - interval '18 days'),
    ('10000000-0000-4000-8000-000000000007', 'github', 'promptdesk/app', 720, 4900, now() - interval '2 days'),
    ('10000000-0000-4000-8000-000000000007', 'domain', 'promptdesk.app', NULL, NULL, now() - interval '20 days')
ON CONFLICT DO NOTHING;

INSERT INTO product_languages (product_id, name, share_bps) VALUES
    ('10000000-0000-4000-8000-000000000001', 'TypeScript', 8200),
    ('10000000-0000-4000-8000-000000000001', 'CSS', 1100),
    ('10000000-0000-4000-8000-000000000001', 'SQL', 700),
    ('10000000-0000-4000-8000-000000000002', 'Ruby', 7400),
    ('10000000-0000-4000-8000-000000000002', 'HTML', 1800),
    ('10000000-0000-4000-8000-000000000002', 'JavaScript', 800),
    ('10000000-0000-4000-8000-000000000003', 'TypeScript', 9100),
    ('10000000-0000-4000-8000-000000000003', 'JavaScript', 900),
    ('10000000-0000-4000-8000-000000000004', 'Python', 8200),
    ('10000000-0000-4000-8000-000000000004', 'HTML', 1200),
    ('10000000-0000-4000-8000-000000000004', 'CSS', 600),
    ('10000000-0000-4000-8000-000000000005', 'Go', 8800),
    ('10000000-0000-4000-8000-000000000005', 'HTML', 1200),
    ('10000000-0000-4000-8000-000000000006', 'PHP', 7600),
    ('10000000-0000-4000-8000-000000000006', 'JavaScript', 1600),
    ('10000000-0000-4000-8000-000000000006', 'CSS', 800),
    ('10000000-0000-4000-8000-000000000007', 'Swift', 7000),
    ('10000000-0000-4000-8000-000000000007', 'SQL', 3000)
ON CONFLICT DO NOTHING;

INSERT INTO product_services (product_id, layer, service, transfers_as, monthly_cost_cents, cost_note, position)
SELECT v.pid::uuid, v.layer, v.service, v.transfers_as, v.cost, v.note, v.pos
FROM (VALUES
    ('10000000-0000-4000-8000-000000000001', 'App', 'Next.js 14 on Vercel', 'Project transfer', 2000::bigint, '', 0),
    ('10000000-0000-4000-8000-000000000001', 'Database', 'Neon Postgres', 'Org ownership change', 1900, '', 1),
    ('10000000-0000-4000-8000-000000000001', 'Email', 'Resend', 'New API key, domain re-verify', 2000, '', 2),
    ('10000000-0000-4000-8000-000000000001', 'Payments', 'Stripe Billing', 'Account ownership transfer', NULL, '% of volume', 3),
    ('10000000-0000-4000-8000-000000000001', 'Errors', 'Sentry', 'Org transfer', 0, '', 4),
    ('10000000-0000-4000-8000-000000000002', 'App', 'Rails on Heroku', 'App transfer', 5000, '', 0),
    ('10000000-0000-4000-8000-000000000002', 'Database', 'Heroku Postgres', 'App transfer', 5000, '', 1),
    ('10000000-0000-4000-8000-000000000002', 'Payments', 'Stripe Billing', 'Account ownership transfer', NULL, '% of volume', 2),
    ('10000000-0000-4000-8000-000000000013', 'App', 'Fly.io', 'Org transfer', 1500, '', 0),
    ('10000000-0000-4000-8000-000000000013', 'Database', 'Neon Postgres', 'Org ownership change', 1900, '', 1),
    ('10000000-0000-4000-8000-000000000013', 'Payments', 'Stripe Billing', 'Account ownership transfer', NULL, '% of volume', 2),
    ('10000000-0000-4000-8000-000000000013', 'Alerts', 'Slack app', 'App ownership transfer', 0, '', 3),
    ('10000000-0000-4000-8000-000000000013', 'Email', 'Postmark', 'New server token', 1500, '', 4),
    ('10000000-0000-4000-8000-000000000013', 'Errors', 'Sentry', 'Org transfer', 0, '', 5),
    ('10000000-0000-4000-8000-000000000013', 'DNS', 'Cloudflare', 'Zone transfer', 0, '', 6),
    ('10000000-0000-4000-8000-000000000003', 'App', 'Node.js on Fly.io', 'Org transfer', 500, '', 0),
    ('10000000-0000-4000-8000-000000000003', 'Queue', 'Upstash Redis', 'Account transfer', 1000, '', 1),
    ('10000000-0000-4000-8000-000000000003', 'DNS', 'Cloudflare', 'Zone transfer', 0, '', 2),
    ('10000000-0000-4000-8000-000000000003', 'Email', 'Loops', 'New API key', 0, '', 3),
    ('10000000-0000-4000-8000-000000000004', 'App', 'Django on Render', 'Team transfer', 2500, '', 0),
    ('10000000-0000-4000-8000-000000000004', 'Database', 'Render Postgres', 'Team transfer', 700, '', 1),
    ('10000000-0000-4000-8000-000000000004', 'Payments', 'Stripe Billing', 'Account ownership transfer', NULL, '% of volume', 2),
    ('10000000-0000-4000-8000-000000000004', 'Email', 'Postmark', 'New server token', 1500, '', 3),
    ('10000000-0000-4000-8000-000000000005', 'Checks', 'Go on Fly.io', 'Org transfer', 1500, '', 0),
    ('10000000-0000-4000-8000-000000000005', 'Status page', 'Cloudflare Pages', 'Project transfer', 0, '', 1),
    ('10000000-0000-4000-8000-000000000005', 'DNS', 'Cloudflare', 'Zone transfer', 0, '', 2),
    ('10000000-0000-4000-8000-000000000006', 'App', 'Laravel on Forge', 'Server transfer', 2400, '', 0),
    ('10000000-0000-4000-8000-000000000006', 'Database', 'MySQL on Forge', 'Server transfer', 0, '', 1),
    ('10000000-0000-4000-8000-000000000006', 'Payments', 'Paddle', 'Vendor account transfer', NULL, '% of volume', 2),
    ('10000000-0000-4000-8000-000000000006', 'OCR', 'OpenAI API', 'New API key', 800, '', 3),
    ('10000000-0000-4000-8000-000000000007', 'App', 'SwiftUI client', 'Repo transfer', 0, '', 0),
    ('10000000-0000-4000-8000-000000000007', 'Backend', 'Supabase', 'Org ownership change', 2500, '', 1),
    ('10000000-0000-4000-8000-000000000007', 'Email', 'Resend', 'New API key, domain re-verify', 0, '', 2)
) AS v (pid, layer, service, transfers_as, cost, note, pos)
WHERE NOT EXISTS (SELECT 1 FROM product_services s WHERE s.product_id = v.pid::uuid);

-- Social profiles and labeled links shown on the public listing page.
-- Re-applied on every seed so an empty earlier run fills in.
UPDATE products AS p SET
    socials = v.socials::jsonb,
    custom_links = v.links::jsonb
FROM (VALUES
    ('10000000-0000-4000-8000-000000000001',
     '[{"platform":"github","url":"https://github.com/shiplog/app"},{"platform":"x","url":"https://x.com/shiplog"}]',
     '[{"label":"Website","url":"https://shiplog.app"},{"label":"Docs","url":"https://shiplog.app/docs"},{"label":"Changelog","url":"https://shiplog.app/changelog"}]'),
    ('10000000-0000-4000-8000-000000000002',
     '[{"platform":"github","url":"https://github.com/formwell/web"},{"platform":"x","url":"https://x.com/formwell"}]',
     '[{"label":"Website","url":"https://formwell.health"},{"label":"Docs","url":"https://formwell.health/docs"}]'),
    ('10000000-0000-4000-8000-000000000003',
     '[{"platform":"github","url":"https://github.com/queuebird/queuebird"},{"platform":"x","url":"https://x.com/queuebird"}]',
     '[{"label":"Website","url":"https://queuebird.dev"},{"label":"Docs","url":"https://queuebird.dev/docs"},{"label":"Waitlist","url":"https://queuebird.dev/waitlist"}]'),
    ('10000000-0000-4000-8000-000000000004',
     '[{"platform":"github","url":"https://github.com/invoicekite/app"},{"platform":"x","url":"https://x.com/invoicekite"}]',
     '[{"label":"Website","url":"https://invoicekite.eu"},{"label":"Docs","url":"https://invoicekite.eu/docs"}]'),
    ('10000000-0000-4000-8000-000000000005',
     '[{"platform":"github","url":"https://github.com/pagepulse/pagepulse"},{"platform":"x","url":"https://x.com/pagepulse"}]',
     '[{"label":"Website","url":"https://pagepulse.dev"},{"label":"Status page","url":"https://status.pagepulse.dev"}]'),
    ('10000000-0000-4000-8000-000000000006',
     '[{"platform":"github","url":"https://github.com/tallyroom/web"},{"platform":"x","url":"https://x.com/tallyroom"}]',
     '[{"label":"Website","url":"https://tallyroom.app"},{"label":"Docs","url":"https://tallyroom.app/docs"}]'),
    ('10000000-0000-4000-8000-000000000007',
     '[{"platform":"github","url":"https://github.com/promptdesk/app"},{"platform":"x","url":"https://x.com/promptdesk"}]',
     '[{"label":"Website","url":"https://promptdesk.app"},{"label":"Docs","url":"https://promptdesk.app/docs"}]')
) AS v (id, socials, links)
WHERE p.id = v.id::uuid;

-- ---------------------------------------------------------------- offers
INSERT INTO offers (id, listing_id, buyer_id, amount_cents, currency, message, status, created_at, decided_at) VALUES
    ('40000000-0000-4000-8000-000000000001', pg_temp.seed_listing_id(1), '00000000-0000-4000-8000-00000000d3e1',
     6000000, 'USD', 'Love the product. Happy to move quickly.', 'accepted', now() - interval '12 days', now() - interval '11 days'),
    ('40000000-0000-4000-8000-000000000002', pg_temp.seed_listing_id(2), '00000000-0000-4000-8000-00000000d3e1',
     14000000, 'USD', 'Interested in Formwell for our clinic network.', 'pending', now() - interval '2 days', NULL),
    ('40000000-0000-4000-8000-000000000003', pg_temp.seed_listing_id(2), '00000000-0000-4000-8000-00000000d3e3',
     13500000, 'USD', '', 'pending', now() - interval '1 day', NULL)
ON CONFLICT (id) DO NOTHING;

-- ---------------------------------------------------------------- ShipLog deal (handover in progress)
INSERT INTO deals (id, listing_id, offer_id, buyer_id, seller_id, amount_cents, asking_price_cents, currency, fee_bps,
                   inspection_days, support_days, non_compete_months, status, agreements_signed_at, funded_at, created_at)
VALUES ('30000000-0000-4000-8000-000000000001', pg_temp.seed_listing_id(1), '40000000-0000-4000-8000-000000000001',
        '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e0', 6000000, 6400000, 'USD', 500,
        7, 30, 12, 'handover_in_progress', now() - interval '9 days', now() - interval '8 days', now() - interval '11 days')
ON CONFLICT (id) DO UPDATE SET non_compete_months = EXCLUDED.non_compete_months;

INSERT INTO deal_agreements (deal_id, kind, body, buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name)
SELECT d.id, v.kind, replace(v.body, '@REF@', 'SLB-' || d.number),
       now() - interval '9 days', now() - interval '9 days', 'Marcus R.', 'Priya N.'
FROM deals d, (VALUES
    ('asset_purchase', $agreement$ASSET PURCHASE AGREEMENT

Template draft generated by Product Exit from the terms of deal @REF@. It has not been approved by a lawyer for this sale and is not legal advice. Have your own lawyer review it before you sign. Text in [SQUARE BRACKETS] marks a point this document does not settle.

Parties
Buyer: Marcus R. (name on Product Exit)
Buyer's legal name and address: [BUYER LEGAL NAME AND ADDRESS]
Seller: Priya N. (name on Product Exit)
Seller's legal name and address: [SELLER LEGAL NAME AND ADDRESS]
Business: ShipLog

Sale
The Seller sells to the Buyer, and the Buyer buys from the Seller, the business named above and the assets listed below.

Assets included
Full source code (GitHub repo + history)
shiplog.app domain and DNS
Stripe account with 186 active subscriptions
Vercel and Neon projects
Customer list and email audience (2,300 contacts)
Brand assets, Figma files and docs
Runbook for deploys, billing and support
30 days of seller support after close

Handover checklist
- GitHub repository
- Vercel project
- Brand assets & docs
- Neon Postgres
- Credentials & secrets
- Customer list & email audience
- Domain: shiplog.app
- Stripe account

Excluded assets and liabilities
[EXCLUDED ASSETS, AND WHICH LIABILITIES THE BUYER TAKES ON: to be agreed by the parties]

Price
$60,000.

Payment
The Buyer pays the price into escrow with Escrow.com. It is released to the Seller when the Buyer accepts the handover or the inspection period ends on Escrow.com's terms.
If the Seller accepts, and the Buyer countersigns, a seller note in the deal room before escrow is funded, that note forms part of this agreement: the amount of its principal is paid on the note's schedule instead of through escrow.
An earnout that both parties agree in the deal room before the sale completes forms part of this agreement.

Inspection
The Buyer has 7 days, starting when the Buyer has confirmed every item on the handover checklist, to inspect what was transferred and to raise an issue in the deal room. Raising an issue pauses the deal.

Related agreements
The IP assignment, transition services, and non-compete and post-sale support agreements in this deal are part of the same sale.

Representations and warranties
[SELLER AND BUYER REPRESENTATIONS AND WARRANTIES: to be agreed by the parties]

Liability
[LIMITS ON LIABILITY AND ANY INDEMNITY: to be agreed by the parties]

Governing law
[GOVERNING LAW: to be agreed by the parties]

Disputes
[DISPUTE RESOLUTION AND COURTS: to be agreed by the parties]

Signing
This agreement is binding once the Buyer and the Seller have each signed it by typing their name in the deal room. Escrow is not funded until both have signed every agreement in this deal. Product Exit is not a party to this agreement.$agreement$),
    ('ip_assignment', $agreement$INTELLECTUAL PROPERTY ASSIGNMENT

Template draft generated by Product Exit from the terms of deal @REF@. It has not been approved by a lawyer for this sale and is not legal advice. Have your own lawyer review it before you sign. Text in [SQUARE BRACKETS] marks a point this document does not settle.

Parties
Buyer: Marcus R. (name on Product Exit)
Buyer's legal name and address: [BUYER LEGAL NAME AND ADDRESS]
Seller: Priya N. (name on Product Exit)
Seller's legal name and address: [SELLER LEGAL NAME AND ADDRESS]
Business: ShipLog

Assignment
In return for the price of $60,000 under the asset purchase agreement for this deal, the Seller assigns to the Buyer all of the Seller's right, title and interest in the intellectual property used in the business, including source code and repositories, documentation, designs, content, data, product and trade names, logos, trademarks, domain names and copyrights, together with the right to sue for infringement.

Assets of the business
Full source code (GitHub repo + history)
shiplog.app domain and DNS
Stripe account with 186 active subscriptions
Vercel and Neon projects
Customer list and email audience (2,300 contacts)
Brand assets, Figma files and docs
Runbook for deploys, billing and support
30 days of seller support after close

When it takes effect
The assignment takes effect when the sale is completed in the deal room. It does not take effect if the deal is cancelled or the price is refunded.

Third-party material
Open-source and other third-party material stays subject to its own licence. The Seller passes on the rights the Seller holds in it, to the extent the licence allows.
[ANY INTELLECTUAL PROPERTY THE SELLER KEEPS, AND ANY CONTRACTOR OR EMPLOYEE RIGHTS STILL TO BE ASSIGNED: to be agreed by the parties]

Further steps
The Seller will sign any further document, and take any reasonable step, needed to record the Buyer as the owner.

Warranties of ownership
[SELLER'S WARRANTIES ABOUT OWNERSHIP AND INFRINGEMENT: to be agreed by the parties]

Governing law
[GOVERNING LAW: to be agreed by the parties]

Disputes
[DISPUTE RESOLUTION AND COURTS: to be agreed by the parties]

Signing
This agreement is binding once the Buyer and the Seller have each signed it by typing their name in the deal room. Escrow is not funded until both have signed every agreement in this deal. Product Exit is not a party to this agreement.$agreement$),
    ('transition_services', $agreement$TRANSITION SERVICES AGREEMENT

Template draft generated by Product Exit from the terms of deal @REF@. It has not been approved by a lawyer for this sale and is not legal advice. Have your own lawyer review it before you sign. Text in [SQUARE BRACKETS] marks a point this document does not settle.

Parties
Buyer: Marcus R. (name on Product Exit)
Buyer's legal name and address: [BUYER LEGAL NAME AND ADDRESS]
Seller: Priya N. (name on Product Exit)
Seller's legal name and address: [SELLER LEGAL NAME AND ADDRESS]
Business: ShipLog

Handover
After escrow is funded, the Seller will transfer each item below to the Buyer, give the Buyer the access and information reasonably needed to take it over, and mark it as sent in the deal room. The Buyer will check each item and confirm it there.

- GitHub repository
- Vercel project
- Brand assets & docs
- Neon Postgres
- Credentials & secrets
- Customer list & email audience
- Domain: shiplog.app
- Stripe account

Support after the handover
For 30 days after the Buyer confirms the handover, the Seller will answer the Buyer's reasonable questions about operating the business, as set out in the non-compete and post-sale support agreement. This is the same support period, not an additional one.

Fees and timing
[ANY FEE FOR THESE SERVICES, AND THE DEADLINE FOR THE HANDOVER: to be agreed by the parties]

Confidential information and personal data
Each party will use the other's non-public information only to carry out this sale. [DATA PROTECTION TERMS FOR CUSTOMER DATA: to be agreed by the parties]

Governing law
[GOVERNING LAW: to be agreed by the parties]

Disputes
[DISPUTE RESOLUTION AND COURTS: to be agreed by the parties]

Signing
This agreement is binding once the Buyer and the Seller have each signed it by typing their name in the deal room. Escrow is not funded until both have signed every agreement in this deal. Product Exit is not a party to this agreement.$agreement$)
) AS v (kind, body)
WHERE d.id = '30000000-0000-4000-8000-000000000001'
-- Never attach text to a signature an earlier seed already made.
ON CONFLICT DO NOTHING;

INSERT INTO deal_agreements (deal_id, kind, body, buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name)
VALUES ('30000000-0000-4000-8000-000000000001', 'non_compete_support',
$contract$Non-compete and post-sale support

This contract is part of the sale of ShipLog on Product Exit. The handover terms below were set by the seller and are frozen when the offer is accepted. It is binding once the buyer and the seller have each signed by typing their name.

Non-compete
For 12 months after the sale is completed, the seller will not create, operate, or acquire a product that competes with ShipLog, and will not help someone else do so.

Post-sale support
For 30 days after the buyer confirms the handover, the seller will answer the buyer's reasonable questions about operating ShipLog. Support is given in the deal room. It does not include new features or an uptime commitment.

The buyer accepts these terms as a condition of the purchase. Escrow is not funded until both parties have signed this contract and the other sale agreements.$contract$,
        now() - interval '9 days', now() - interval '9 days', 'Marcus R.', 'Priya N.')
ON CONFLICT (deal_id, kind) DO UPDATE SET body = EXCLUDED.body;

INSERT INTO handover_items (id, deal_id, kind, code, title, detail, position, seller_sent_at, buyer_confirmed_at) VALUES
    ('50000000-0000-4000-8000-000000000001', '30000000-0000-4000-8000-000000000001', 'github_repo', 'GH', 'GitHub repository',
     'shiplog/app transferred to your org, full history', 0, now() - interval '6 days', now() - interval '5 days'),
    ('50000000-0000-4000-8000-000000000002', '30000000-0000-4000-8000-000000000001', 'hosting', 'VC', 'Vercel project',
     'Project and env vars moved to your team', 1, now() - interval '2 days', now() - interval '1 day'),
    ('50000000-0000-4000-8000-000000000003', '30000000-0000-4000-8000-000000000001', 'docs', 'FG', 'Brand assets & docs',
     'Figma files, logo pack, runbook', 2, now() - interval '4 days', now() - interval '3 days'),
    ('50000000-0000-4000-8000-000000000004', '30000000-0000-4000-8000-000000000001', 'database', 'PG', 'Neon Postgres',
     'Org ownership changed to you', 3, now() - interval '20 hours', NULL),
    ('50000000-0000-4000-8000-000000000005', '30000000-0000-4000-8000-000000000001', 'credentials', 'KEY', 'Credentials & secrets',
     'Shared vault; rotate keys after confirming', 4, now() - interval '18 hours', NULL),
    ('50000000-0000-4000-8000-000000000006', '30000000-0000-4000-8000-000000000001', 'email_list', 'CSV', 'Customer list & email audience',
     '2,300 contacts, export plus Resend audience', 5, now() - interval '16 hours', NULL),
    ('50000000-0000-4000-8000-000000000007', '30000000-0000-4000-8000-000000000001', 'domain', 'DNS', 'Domain: shiplog.app',
     'Registrar transfer, auth code pending', 6, NULL, NULL),
    ('50000000-0000-4000-8000-000000000008', '30000000-0000-4000-8000-000000000001', 'payment_processor', 'S', 'Stripe account',
     'Ownership transfer keeps all 186 subscriptions', 7, NULL, NULL)
ON CONFLICT (id) DO NOTHING;

INSERT INTO deal_events (deal_id, actor_id, kind, data, created_at)
SELECT '30000000-0000-4000-8000-000000000001', e.actor::uuid, e.kind, e.data::jsonb, now() - e.ago::interval
FROM (VALUES
    ('00000000-0000-4000-8000-00000000d3e0', 'deal_opened', '{"amountCents": 6000000}', '11 days'),
    (NULL, 'agreements_complete', '{}', '9 days'),
    (NULL, 'funded', '{"amountCents": 6000000}', '8 days'),
    ('00000000-0000-4000-8000-00000000d3e1', 'item_confirmed', '{"title": "GitHub repository"}', '5 days'),
    ('00000000-0000-4000-8000-00000000d3e1', 'item_confirmed', '{"title": "Brand assets & docs"}', '3 days'),
    ('00000000-0000-4000-8000-00000000d3e1', 'item_confirmed', '{"title": "Vercel project"}', '1 day')
) AS e (actor, kind, data, ago)
WHERE NOT EXISTS (SELECT 1 FROM deal_events WHERE deal_id = '30000000-0000-4000-8000-000000000001');

INSERT INTO messages (deal_id, sender_id, body, created_at)
SELECT '30000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-00000000d3e0',
       'Started the domain transfer. The registrar says up to 5 days; I will post the auth code here once it arrives.',
       now() - interval '3 hours'
WHERE NOT EXISTS (SELECT 1 FROM messages WHERE deal_id = '30000000-0000-4000-8000-000000000001');

-- ---------------------------------------------------------------- listing types
-- Most demo products are web apps, the column's default. Promptdesk is an app
-- on phones, and Tallymatch (in the catalogue below) is sold as a company.
UPDATE products SET asset_type = 'mobile_app' WHERE id = '10000000-0000-4000-8000-000000000007';

-- Channel listings are off by default; the demo data has one.
INSERT INTO platform_settings (key, value) VALUES ('channel_listings_enabled', 'true')
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;

-- A YouTube channel. It has no website, tech stack, metrics or verifications,
-- and billing_model is only a placeholder. The channel is fictional.
INSERT INTO products (id, owner_id, name, tagline, description, category, billing_model, asset_type, stage, tech_stack, website_url, started_on, runbook) VALUES
    ('10000000-0000-4000-8000-000000000008', '00000000-0000-4000-8000-00000000d3e2', 'Small Engine Bench',
     'Faceless repair tutorials for mowers, chainsaws and generators.',
     'Small Engine Bench is a faceless YouTube channel of small-engine repair tutorials: hands, tools and a voice-over, never a presenter. There are 214 videos, and most views come from search, so older videos keep earning. A freelance editor and a voice artist make one video a week from a shared script template, and both are willing to stay on. Income is AdSense plus a few parts-store affiliate links.',
     'media', 'subscription', 'social_channel', 'post_revenue', '{}', NULL, current_date - interval '29 months',
     'One video a week: script template, filming notes, editor and voice artist contacts are in the shared folder.')
ON CONFLICT (id) DO UPDATE SET owner_id = EXCLUDED.owner_id, name = EXCLUDED.name,
    tagline = EXCLUDED.tagline, description = EXCLUDED.description, runbook = EXCLUDED.runbook,
    stage = EXCLUDED.stage, category = EXCLUDED.category, asset_type = EXCLUDED.asset_type;

INSERT INTO channel_details (product_id, platform, channel_url, niche, subscribers, monthly_views, monetized, brand_account,
    active_strikes, content_notes, monthly_revenue_cents, monthly_profit_cents) VALUES
    ('10000000-0000-4000-8000-000000000008', 'youtube', 'https://www.youtube.com/@productexit-demo-engine-bench', 'Small engine repair',
     48200, 310000, true, true, 0,
     'All footage is original. The voice-over is a hired artist with a written release, and the music is licensed from a subscription library.',
     74000, 52000)
ON CONFLICT (product_id) DO UPDATE SET platform = EXCLUDED.platform, channel_url = EXCLUDED.channel_url, niche = EXCLUDED.niche,
    subscribers = EXCLUDED.subscribers, monthly_views = EXCLUDED.monthly_views, monetized = EXCLUDED.monetized,
    brand_account = EXCLUDED.brand_account, active_strikes = EXCLUDED.active_strikes, content_notes = EXCLUDED.content_notes,
    monthly_revenue_cents = EXCLUDED.monthly_revenue_cents, monthly_profit_cents = EXCLUDED.monthly_profit_cents;

-- Staff approved its revenue exports (no files in the demo). It matches the
-- channel's address and revenue above, or it would not count.
INSERT INTO channel_revenue_reviews (id, product_id, status, channel_url, monthly_revenue_cents, period_from, period_to, submitted_at, decided_at) VALUES
    ('c1000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000008', 'approved',
     'https://www.youtube.com/@productexit-demo-engine-bench', 74000,
     (date_trunc('month', current_date) - interval '12 months')::date, (date_trunc('month', current_date) - interval '1 day')::date,
     now() - interval '6 days', now() - interval '5 days')
ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status, channel_url = EXCLUDED.channel_url,
    monthly_revenue_cents = EXCLUDED.monthly_revenue_cents;

INSERT INTO listings (id, product_id, status, asking_price_cents, published_at, sale_reason, support_days, non_compete_months, price_confirmed_at) VALUES
    (pg_temp.seed_listing_id(8), '10000000-0000-4000-8000-000000000008', 'published', 1980000, now() - interval '3 days',
     'I have run out of repair topics I can film in my own garage. The search traffic is steady and the team can carry on without me.',
     30, 12, now() - interval '4 days')
ON CONFLICT (id) DO UPDATE SET sale_reason = EXCLUDED.sale_reason, support_days = EXCLUDED.support_days,
    non_compete_months = EXCLUDED.non_compete_months, price_confirmed_at = EXCLUDED.price_confirmed_at;

INSERT INTO listing_inclusions (listing_id, label, position)
SELECT pg_temp.seed_listing_id(8), v.label, v.pos
FROM (VALUES ('YouTube channel (primary ownership of its Brand Account)', 0), ('214 published videos and their source files', 1),
             ('Channel art, intro and thumbnail templates', 2), ('Script template and 20 unused scripts', 3),
             ('Editor and voice artist introductions', 4), ('30 days of seller support after close', 5)) AS v (label, pos)
WHERE NOT EXISTS (SELECT 1 FROM listing_inclusions WHERE listing_id = pg_temp.seed_listing_id(8));

-- ================================================================ catalogue
-- Fourteen more marketplace listings. All fictional: names, numbers and copy
-- are invented (modelled on typical small-SaaS deals, roughly 2-3x ARR), and any
-- resemblance to a real product is coincidental. One row per product in a
-- temp table, fanned out into every table the marketplace and listing page read.
DROP TABLE IF EXISTS seed_catalog;
CREATE TEMP TABLE seed_catalog (
    n             INT PRIMARY KEY,   -- id suffix: products 1000..-000000000<n>, listings 2000..-000000000<n>
    owner         UUID NOT NULL,
    name          TEXT NOT NULL,
    tagline       TEXT NOT NULL,
    description   TEXT NOT NULL,
    sale_reason   TEXT NOT NULL,
    category      TEXT NOT NULL,
    billing       TEXT NOT NULL,
    stage         TEXT NOT NULL,
    stack         TEXT[] NOT NULL,
    website       TEXT,
    age_months    INT NOT NULL,
    price_cents   BIGINT NOT NULL,
    days_listed   INT NOT NULL,
    mrr_cents     BIGINT,            -- latest month; NULL for pre-revenue
    customers     INT,
    growth_bps    INT,               -- average month-over-month growth for the history
    churn_bps     INT,
    nrr_bps       INT,
    rev_source    TEXT,              -- stripe | paddle | self_reported
    verified      TEXT[] NOT NULL,   -- passed checks: revenue, code_scan, domain
    repo          TEXT,
    commits       INT,
    coverage_bps  INT,
    domain        TEXT,
    support_days  INT,
    non_compete   INT,
    traction      JSONB NOT NULL,    -- [{"label","value"}] for pre-revenue
    languages     JSONB NOT NULL,    -- {"Go": 7800, ...} in basis points
    services      JSONB NOT NULL,    -- [{"layer","service","transfers_as","cost","note"}]
    inclusions    TEXT[] NOT NULL
) ON COMMIT DROP;

INSERT INTO seed_catalog VALUES
(101, '00000000-0000-4000-8000-00000000d3e4', 'Rostrly', 'Staff scheduling and shift swaps for independent restaurants.',
 'Rostrly replaces the spreadsheet-and-group-chat rota at independent restaurants. Managers build the week in minutes, staff swap shifts from their phones, and labour cost is tracked against forecast sales. Almost all customers came from a POS marketplace listing and word of mouth.',
 'I''ve run it alongside a day job for two and a half years. It deserves an owner who can add payroll integrations.',
 'hospitality', 'seat_based', 'post_revenue', '{Rails,Postgres,Hotwire}', 'https://rostrly.app', 31, 21000000, 2,
 685000, 212, 260, 280, 10600, 'stripe', '{revenue,code_scan,domain}', 'rostrly/app', 4210, 6800, 'rostrly.app', 30, 24,
 '[]', '{"Ruby": 7100, "HTML": 1600, "JavaScript": 900, "CSS": 400}',
 '[{"layer":"App","service":"Rails on Render","transfers_as":"Team transfer","cost":8500,"note":""},
   {"layer":"Database","service":"Render Postgres","transfers_as":"Team transfer","cost":2000,"note":""},
   {"layer":"Email","service":"Postmark","transfers_as":"New server token","cost":1500,"note":""},
   {"layer":"Payments","service":"Stripe Billing","transfers_as":"Account ownership transfer","cost":null,"note":"% of volume"},
   {"layer":"SMS","service":"Twilio","transfers_as":"Subaccount transfer","cost":4200,"note":""}]',
 '{"Full source code (GitHub repo + history)","rostrly.app domain and DNS","Stripe account with 212 active subscriptions","Render team and Postgres database","POS marketplace listing","30 days of seller support after close"}'),

(102, '00000000-0000-4000-8000-00000000d3e4', 'Tallymatch', 'Automated bank reconciliation for bookkeepers on Xero and QuickBooks.',
 'Tallymatch pulls bank feeds and ledger entries, then matches them with rules plus a learned model so bookkeepers only review the exceptions. Customers are small bookkeeping firms paying per connected client file. Net revenue retention is above 110% because firms add clients over time.',
 'My co-founder and I are moving on to a larger accounting product and want Tallymatch in good hands.',
 'finance', 'subscription', 'post_revenue', '{Django,Postgres,Celery}', 'https://tallymatch.io', 38, 39500000, 4,
 1140000, 96, 210, 190, 11200, 'stripe', '{revenue,code_scan,domain}', 'tallymatch/core', 6840, 7400, 'tallymatch.io', 60, 24,
 '[]', '{"Python": 7800, "TypeScript": 1400, "HTML": 800}',
 '[{"layer":"App","service":"Django on AWS ECS","transfers_as":"AWS account transfer","cost":21000,"note":""},
   {"layer":"Database","service":"Amazon RDS Postgres","transfers_as":"AWS account transfer","cost":9800,"note":""},
   {"layer":"Queue","service":"Redis on ElastiCache","transfers_as":"AWS account transfer","cost":3100,"note":""},
   {"layer":"Payments","service":"Stripe Billing","transfers_as":"Account ownership transfer","cost":null,"note":"% of volume"},
   {"layer":"Integrations","service":"Xero and QuickBooks apps","transfers_as":"Developer app ownership change","cost":0,"note":""}]',
 '{"Full source code (GitHub repo + history)","Xero and QuickBooks marketplace apps","Stripe account with 96 firms","AWS account (ECS, RDS, ElastiCache)","Matching model weights and training data","60 days of seller support after close"}'),

(103, '00000000-0000-4000-8000-00000000d3e2', 'Bioframe', 'Link-in-bio pages and lightweight portfolio sites for creators.',
 'Bioframe gives creators a fast link-in-bio page that grows into a small portfolio site, with a custom domain on the paid plan. It has a large free tier, and around 4% of active users convert. Traffic is mostly organic from "made with Bioframe" footers.',
 'It''s profitable but I''ve lost interest in the creator space. Happy to help with the transition.',
 'media', 'subscription', 'post_revenue', '{Next.js,Supabase}', 'https://bioframe.page', 20, 7800000, 5,
 312000, 1480, 330, 650, 9300, 'paddle', '{revenue}', 'bioframe/web', 1520, 4100, 'bioframe.page', 14, 12,
 '[]', '{"TypeScript": 8600, "CSS": 1000, "SQL": 400}',
 '[{"layer":"App","service":"Next.js on Vercel","transfers_as":"Project transfer","cost":2000,"note":""},
   {"layer":"Database","service":"Supabase","transfers_as":"Org ownership change","cost":2500,"note":""},
   {"layer":"Payments","service":"Paddle","transfers_as":"Vendor account transfer","cost":null,"note":"% of volume"},
   {"layer":"Domains","service":"Cloudflare for SaaS","transfers_as":"Zone transfer","cost":1000,"note":""}]',
 '{"Full source code (GitHub repo + history)","bioframe.page domain","Paddle account with 1,480 subscribers","Vercel and Supabase projects","Template library and brand assets"}'),

(104, '00000000-0000-4000-8000-00000000d3e5', 'Briefwell', 'Case, deadline and court-date tracking for solo law firms.',
 'Briefwell keeps a solo attorney''s matters, statutory deadlines and court dates in one calendar, with reminders sent to clients by email and SMS. Customers are sticky: average tenure is over two years and monthly churn sits near 1%.',
 'I built it for my partner''s practice. We''re relocating and I want to focus on one product.',
 'legal', 'subscription', 'post_revenue', '{Laravel,MySQL,Vue}', 'https://briefwell.com', 44, 13200000, 7,
 440000, 63, 120, 120, 10100, 'stripe', '{revenue,code_scan}', 'briefwell/app', 3970, 5200, 'briefwell.com', 30, 36,
 '[]', '{"PHP": 6400, "Vue": 2300, "Blade": 900, "CSS": 400}',
 '[{"layer":"App","service":"Laravel Forge on DigitalOcean","transfers_as":"Server and Forge account transfer","cost":4800,"note":""},
   {"layer":"Database","service":"DigitalOcean Managed MySQL","transfers_as":"Team transfer","cost":3000,"note":""},
   {"layer":"SMS","service":"Twilio","transfers_as":"Subaccount transfer","cost":1800,"note":""},
   {"layer":"Payments","service":"Stripe Billing","transfers_as":"Account ownership transfer","cost":null,"note":"% of volume"}]',
 '{"Full source code (GitHub repo + history)","briefwell.com domain and DNS","Stripe account with 63 firms","Court-rules deadline dataset","30 days of seller support after close"}'),

(105, '00000000-0000-4000-8000-00000000d3e2', 'Pricepeek', 'Competitor price tracking and alerts for Shopify stores.',
 'Pricepeek watches competitor product pages and alerts Shopify merchants when prices or stock change, with optional automatic repricing rules. Plans are priced by the number of tracked SKUs. It is installed from the Shopify App Store.',
 'I''m going full-time on a different app and can''t give Pricepeek the attention it needs.',
 'ecommerce', 'usage_based', 'post_revenue', '{TypeScript,Postgres,Redis}', 'https://pricepeek.app', 15, 5400000, 9,
 226000, 174, 480, 410, 10300, 'stripe', '{revenue}', 'pricepeek/app', 1190, 3800, 'pricepeek.app', 14, 12,
 '[]', '{"TypeScript": 9100, "SQL": 600, "CSS": 300}',
 '[{"layer":"App","service":"Node on Fly.io","transfers_as":"Org transfer","cost":3400,"note":""},
   {"layer":"Database","service":"Neon Postgres","transfers_as":"Org ownership change","cost":1900,"note":""},
   {"layer":"Crawling","service":"Residential proxy pool","transfers_as":"Account transfer","cost":6500,"note":""},
   {"layer":"Billing","service":"Shopify Billing API","transfers_as":"Partner app transfer","cost":null,"note":"20% rev share"}]',
 '{"Full source code (GitHub repo + history)","Shopify App Store listing and reviews","174 active installs","Fly.io org and Neon database","14 days of seller support after close"}'),

(106, '00000000-0000-4000-8000-00000000d3e5', 'Recapcast', 'Transcripts, show notes and clips for podcasters, generated in minutes.',
 'Recapcast takes a podcast episode and returns a transcript, chapter markers, show notes and suggested short clips. Customers buy monthly hour bundles and top up when they exceed them. Margins depend on model costs, which have fallen by half this year.',
 'An offer to join an AI lab came up and I can''t run this at the same time.',
 'media', 'usage_based', 'post_revenue', '{Python,FastAPI,Postgres}', 'https://recapcast.fm', 13, 24000000, 1,
 890000, 640, 900, 540, 11800, 'stripe', '{revenue,code_scan,domain}', 'recapcast/api', 2240, 6100, 'recapcast.fm', 30, 12,
 '[]', '{"Python": 6900, "TypeScript": 2600, "CSS": 500}',
 '[{"layer":"API","service":"FastAPI on Modal","transfers_as":"Workspace transfer","cost":38000,"note":""},
   {"layer":"Web","service":"Next.js on Vercel","transfers_as":"Project transfer","cost":2000,"note":""},
   {"layer":"Database","service":"Neon Postgres","transfers_as":"Org ownership change","cost":1900,"note":""},
   {"layer":"Storage","service":"Cloudflare R2","transfers_as":"Bucket migration","cost":2600,"note":""},
   {"layer":"Payments","service":"Stripe Billing","transfers_as":"Account ownership transfer","cost":null,"note":"% of volume"}]',
 '{"Full source code (GitHub repo + history)","recapcast.fm domain and DNS","Stripe account with 640 customers","Prompt library and evaluation set","Modal, Vercel and Neon accounts","30 days of seller support after close"}'),

(107, '00000000-0000-4000-8000-00000000d3e2', 'Firstweek', 'Onboarding checklists and welcome flows for new hires at small companies.',
 'Firstweek turns a company''s onboarding doc into a checklist that assigns tasks to IT, the manager and the new hire, with reminders in Slack. Revenue is self-reported for now; the Stripe connection is being set up.',
 'It never became my main focus. The code is clean and it''s ready for someone who will sell it to HR teams.',
 'human_resources', 'seat_based', 'post_revenue', '{Go,Postgres,React}', 'https://firstweek.so', 18, 4100000, 11,
 158000, 47, 300, 320, 9900, 'self_reported', '{}', NULL, NULL, NULL, 'firstweek.so', 14, 12,
 '[]', '{"Go": 5800, "TypeScript": 3600, "CSS": 600}',
 '[{"layer":"App","service":"Go on Railway","transfers_as":"Project transfer","cost":2000,"note":""},
   {"layer":"Database","service":"Railway Postgres","transfers_as":"Project transfer","cost":1000,"note":""},
   {"layer":"Chat","service":"Slack app","transfers_as":"App ownership transfer","cost":0,"note":""}]',
 '{"Full source code","firstweek.so domain","Slack app listing","47 customer accounts"}'),

(108, '00000000-0000-4000-8000-00000000d3e4', 'Quotefox', 'Proposals, quotes and e-signatures for creative agencies.',
 'Quotefox lets agencies send branded proposals with optional line items, collect an e-signature and take a deposit in one flow. Most customers are design and video studios with two to ten people.',
 'I''m selling to fund a hardware project. Quotefox is stable and needs very little maintenance.',
 'professional_services', 'subscription', 'post_revenue', '{Elixir,Phoenix,Postgres}', 'https://quotefox.co', 27, 15000000, 13,
 530000, 118, 190, 240, 10500, 'stripe', '{revenue,domain}', 'quotefox/app', 3310, 7900, 'quotefox.co', 30, 24,
 '[]', '{"Elixir": 7300, "HEEx": 1500, "JavaScript": 800, "CSS": 400}',
 '[{"layer":"App","service":"Phoenix on Fly.io","transfers_as":"Org transfer","cost":4200,"note":""},
   {"layer":"Database","service":"Fly Postgres","transfers_as":"Org transfer","cost":2900,"note":""},
   {"layer":"Signatures","service":"In-house e-signature + audit trail","transfers_as":"Included in code","cost":0,"note":""},
   {"layer":"Payments","service":"Stripe Connect","transfers_as":"Platform account transfer","cost":null,"note":"% of volume"}]',
 '{"Full source code (GitHub repo + history)","quotefox.co domain and DNS","Stripe account with 118 agencies","Proposal template library","30 days of seller support after close"}'),

(109, '00000000-0000-4000-8000-00000000d3e5', 'Migraguard', 'Catches unsafe Postgres migrations in CI before they lock production.',
 'Migraguard runs in CI, replays each migration against a shadow database and flags lock-heavy or table-rewriting statements with a suggested safe rewrite. The open-source CLI has an active community; the hosted team plan is in private beta.',
 'I''d rather keep working on the OSS core and hand the commercial product to someone who enjoys selling to dev teams.',
 'developer_tools', 'usage_based', 'pre_revenue', '{Go}', 'https://migraguard.dev', 5, 1800000, 3,
 NULL, NULL, NULL, NULL, NULL, NULL, '{code_scan}', 'migraguard/migraguard', 870, 8300, 'migraguard.dev', 30, 0,
 '[{"label": "GitHub stars", "value": 2300}, {"label": "Waitlist", "value": 610}]', '{"Go": 9400, "Shell": 600}',
 '[{"layer":"CI","service":"GitHub Actions marketplace app","transfers_as":"Org transfer","cost":0,"note":""},
   {"layer":"Hosted","service":"Fly.io","transfers_as":"Org transfer","cost":1200,"note":""}]',
 '{"Commercial hosted product source code","migraguard.dev domain","GitHub Actions marketplace listing","Beta waitlist (610 teams)","Brand assets"}'),

(110, '00000000-0000-4000-8000-00000000d3e2', 'Snipcap', 'Automatic captions and highlight cuts for short-form video.',
 'Snipcap transcribes a talking-head video, burns in styled captions and suggests the strongest 30-second cuts for Reels and Shorts. It is in open beta with a paid plan launching next month.',
 'Built it in a hackathon and it took off. I don''t want to run a consumer subscription business.',
 'media', 'subscription', 'pre_revenue', '{Next.js,Python}', 'https://snipcap.video', 4, 2200000, 6,
 NULL, NULL, NULL, NULL, NULL, NULL, '{code_scan}', 'snipcap/app', 640, 3500, 'snipcap.video', 14, 12,
 '[{"label": "Beta users", "value": 890}, {"label": "Waitlist", "value": 3400}]', '{"TypeScript": 6200, "Python": 3400, "CSS": 400}',
 '[{"layer":"Web","service":"Next.js on Vercel","transfers_as":"Project transfer","cost":2000,"note":""},
   {"layer":"Rendering","service":"GPU workers on RunPod","transfers_as":"Account transfer","cost":9000,"note":""},
   {"layer":"Storage","service":"Cloudflare R2","transfers_as":"Bucket migration","cost":800,"note":""}]',
 '{"Full source code (GitHub repo + history)","snipcap.video domain","890 beta user accounts and 3,400 waitlist emails","Caption style presets"}'),

(111, '00000000-0000-4000-8000-00000000d3e4', 'Leasenook', 'Maintenance requests and tenant messaging for small landlords.',
 'Leasenook gives landlords with one to fifty units a simple inbox for maintenance requests with photos, contractor assignment and tenant updates by text. It is free during the pilot with three property managers.',
 'I''m a landlord, not a software company. I''d like it to go to a builder who can take it to market.',
 'real_estate', 'subscription', 'pre_revenue', '{Rails,Postgres}', 'https://leasenook.com', 7, 950000, 14,
 NULL, NULL, NULL, NULL, NULL, NULL, '{}', 'leasenook/app', 410, NULL, NULL, 14, 0,
 '[{"label": "Beta users", "value": 64}, {"label": "Units managed", "value": 410}]', '{"Ruby": 7600, "HTML": 1700, "CSS": 700}',
 '[{"layer":"App","service":"Rails on Heroku","transfers_as":"App transfer","cost":2500,"note":""},
   {"layer":"SMS","service":"Twilio","transfers_as":"Subaccount transfer","cost":600,"note":""}]',
 '{"Full source code (GitHub repo + history)","leasenook.com domain","Pilot customer agreements","Brand assets"}'),

(112, '00000000-0000-4000-8000-00000000d3e5', 'Envwarden', 'Secrets and environment variables synced across dev, CI and production.',
 'Envwarden keeps environment variables in one encrypted vault and syncs them to local machines, CI providers and hosting platforms, with audit logs and per-environment access. Teams pay per seat.',
 'I want to work on infrastructure full-time at a larger company. Envwarden is profitable and low-touch.',
 'security', 'seat_based', 'post_revenue', '{Rust,Postgres,SvelteKit}', 'https://envwarden.dev', 22, 8400000, 16,
 294000, 88, 240, 230, 10800, 'stripe', '{revenue,code_scan,domain}', 'envwarden/envwarden', 2580, 8100, 'envwarden.dev', 30, 24,
 '[]', '{"Rust": 6600, "TypeScript": 2400, "Svelte": 1000}',
 '[{"layer":"API","service":"Rust on Fly.io","transfers_as":"Org transfer","cost":3600,"note":""},
   {"layer":"Database","service":"Neon Postgres","transfers_as":"Org ownership change","cost":1900,"note":""},
   {"layer":"Keys","service":"AWS KMS","transfers_as":"Key re-wrap to buyer account","cost":400,"note":""},
   {"layer":"Payments","service":"Stripe Billing","transfers_as":"Account ownership transfer","cost":null,"note":"% of volume"}]',
 '{"Full source code (GitHub repo + history)","envwarden.dev domain and DNS","CLI package names on crates.io and npm","Stripe account with 88 teams","Security audit report (2026)","30 days of seller support after close"}'),

(113, '00000000-0000-4000-8000-00000000d3e4', 'Estitax', 'Quarterly tax estimates and set-aside reminders for US freelancers.',
 'Estitax connects to a freelancer''s bank account, categorises income, estimates quarterly federal and state tax and reminds them to set money aside before each deadline. It is in beta ahead of the January estimated-tax deadline.',
 'My day job now conflicts with fintech side projects, so I need to sell before launch.',
 'finance', 'subscription', 'pre_revenue', '{SvelteKit,Supabase}', 'https://estitax.com', 3, 1200000, 18,
 NULL, NULL, NULL, NULL, NULL, NULL, '{code_scan}', 'estitax/web', 350, 5600, 'estitax.com', 30, 12,
 '[{"label": "Waitlist", "value": 1150}, {"label": "Beta users", "value": 210}]', '{"TypeScript": 6800, "Svelte": 2600, "SQL": 600}',
 '[{"layer":"App","service":"SvelteKit on Vercel","transfers_as":"Project transfer","cost":2000,"note":""},
   {"layer":"Database","service":"Supabase","transfers_as":"Org ownership change","cost":2500,"note":""},
   {"layer":"Banking","service":"Plaid","transfers_as":"New production keys after review","cost":0,"note":"per connection"}]',
 '{"Full source code (GitHub repo + history)","estitax.com domain","Tax-rate tables for all 50 states","Beta users and waitlist emails"}'),

(114, '00000000-0000-4000-8000-00000000d3e5', 'Dunwell', 'Failed-payment recovery emails and in-app prompts for Stripe SaaS.',
 'Dunwell plugs into a SaaS company''s Stripe account and runs smart retries, dunning emails and in-app card-update prompts. It typically recovers 30-40% of failed payments, so the product is easy to justify. Customers pay a flat monthly fee by revenue tier.',
 'I have two products and I''m keeping the other one. Dunwell runs itself; support is a few emails a week.',
 'finance', 'subscription', 'post_revenue', '{Next.js,Postgres}', 'https://dunwell.io', 29, 23000000, 21,
 760000, 154, 230, 210, 10900, 'stripe', '{revenue,code_scan,domain}', 'dunwell/app', 3880, 7000, 'dunwell.io', 30, 24,
 '[]', '{"TypeScript": 8800, "SQL": 800, "CSS": 400}',
 '[{"layer":"App","service":"Next.js on Vercel","transfers_as":"Project transfer","cost":4000,"note":""},
   {"layer":"Workers","service":"Inngest","transfers_as":"Workspace transfer","cost":5000,"note":""},
   {"layer":"Database","service":"Neon Postgres","transfers_as":"Org ownership change","cost":1900,"note":""},
   {"layer":"Email","service":"Resend","transfers_as":"New API key, domain re-verify","cost":2000,"note":""},
   {"layer":"Payments","service":"Stripe Billing","transfers_as":"Account ownership transfer","cost":null,"note":"% of volume"}]',
 '{"Full source code (GitHub repo + history)","dunwell.io domain and DNS","Stripe Apps listing","Stripe account with 154 customers","Email template library","30 days of seller support after close"}');

-- Products and listings.
INSERT INTO products (id, owner_id, name, tagline, description, category, billing_model, stage, tech_stack, website_url, started_on, runbook)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid, c.owner, c.name, c.tagline, c.description,
       c.category, c.billing, c.stage, c.stack, c.website, current_date - make_interval(months => c.age_months),
       'Deploys, billing and support steps are documented in docs/runbook.md.'
FROM seed_catalog c
ON CONFLICT (id) DO UPDATE SET owner_id = EXCLUDED.owner_id, description = EXCLUDED.description,
    category = EXCLUDED.category;

INSERT INTO listings (id, product_id, status, asking_price_cents, published_at, sale_reason, support_days, non_compete_months, price_confirmed_at)
SELECT pg_temp.seed_listing_id(c.n),
       ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid,
       'published', c.price_cents, now() - make_interval(days => c.days_listed), c.sale_reason,
       c.support_days, c.non_compete, now() - make_interval(days => c.days_listed + 1)
FROM seed_catalog c
ON CONFLICT (id) DO NOTHING;

-- Tallymatch is a company with two founders: its shares are for sale.
UPDATE products SET asset_type = 'company' WHERE id = '10000000-0000-4000-8000-000000000102';
UPDATE listings SET sale_types_accepted = ARRAY['share'] WHERE id = pg_temp.seed_listing_id(102);

INSERT INTO listing_inclusions (listing_id, label, position)
SELECT pg_temp.seed_listing_id(c.n), i.label, i.pos - 1
FROM seed_catalog c, unnest(c.inclusions) WITH ORDINALITY AS i (label, pos)
WHERE NOT EXISTS (SELECT 1 FROM listing_inclusions li
                  WHERE li.listing_id = pg_temp.seed_listing_id(c.n));

-- Demo listings that already chose handover terms are signed by their seller.
UPDATE listings l
SET handover_signed_at = COALESCE(l.handover_signed_at, COALESCE(l.price_confirmed_at, now())),
    handover_signed_name = CASE WHEN l.handover_signed_name = '' THEN u.display_name ELSE l.handover_signed_name END
FROM products p
JOIN users u ON u.id = p.owner_id
WHERE l.product_id = p.id
  AND l.support_days IS NOT NULL
  AND l.non_compete_months IS NOT NULL
  AND (l.handover_signed_at IS NULL OR l.handover_signed_name = '');

-- 12 months of history for post-revenue products, growing at growth_bps a month
-- into the latest month's figures. Churn and NRR are on the latest month only.
INSERT INTO product_metrics (product_id, period, mrr_cents, revenue_cents, paying_customers, churn_bps, nrr_bps, source)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid,
       (date_trunc('month', current_date) - make_interval(months => k))::date,
       round(c.mrr_cents / power(1 + c.growth_bps / 10000.0, k))::bigint,
       round(c.mrr_cents / power(1 + c.growth_bps / 10000.0, k))::bigint,
       round(c.customers / power(1 + c.growth_bps / 10000.0, k))::int,
       CASE WHEN k = 0 THEN c.churn_bps END,
       CASE WHEN k = 0 THEN c.nrr_bps END,
       c.rev_source
FROM seed_catalog c, generate_series(0, 11) AS k
WHERE c.mrr_cents IS NOT NULL
ON CONFLICT DO NOTHING;

INSERT INTO traction_signals (product_id, label, value, position)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid, t.value ->> 'label', (t.value ->> 'value')::bigint, t.pos - 1
FROM seed_catalog c, jsonb_array_elements(c.traction) WITH ORDINALITY AS t (value, pos)
ON CONFLICT DO NOTHING;

INSERT INTO product_verifications (product_id, kind, status, detail, verified_at)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid, v.kind, 'passed',
       CASE v.kind
           WHEN 'revenue' THEN 'Read-only ' || CASE c.rev_source WHEN 'paddle' THEN 'Paddle' ELSE 'Stripe' END || ' connection'
           WHEN 'code_scan' THEN 'No secrets in history, licenses OK'
           ELSE 'DNS TXT record'
       END,
       now() - make_interval(hours => 3 + c.n % 20)
FROM seed_catalog c, unnest(c.verified) AS v (kind)
ON CONFLICT DO NOTHING;

INSERT INTO product_sources (product_id, kind, external_ref, commit_count, test_coverage_bps, last_synced_at)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid, s.kind, s.ref, s.commits, s.coverage, now() - interval '3 hours'
FROM seed_catalog c,
     LATERAL (VALUES ('github', c.repo, c.commits, c.coverage_bps),
                     (CASE WHEN c.rev_source IN ('stripe', 'paddle') THEN c.rev_source END, 'Revenue, subscriptions', NULL::int, NULL::int),
                     ('domain', c.domain, NULL::int, NULL::int)) AS s (kind, ref, commits, coverage)
WHERE s.kind IS NOT NULL AND s.ref IS NOT NULL
ON CONFLICT DO NOTHING;

INSERT INTO product_languages (product_id, name, share_bps)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid, l.key, l.value::int
FROM seed_catalog c, jsonb_each_text(c.languages) AS l
ON CONFLICT DO NOTHING;

INSERT INTO product_services (product_id, layer, service, transfers_as, monthly_cost_cents, cost_note, position)
SELECT ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid,
       s.value ->> 'layer', s.value ->> 'service', s.value ->> 'transfers_as',
       (s.value ->> 'cost')::bigint, s.value ->> 'note', s.pos - 1
FROM seed_catalog c, jsonb_array_elements(c.services) WITH ORDINALITY AS s (value, pos)
WHERE NOT EXISTS (SELECT 1 FROM product_services ps
                  WHERE ps.product_id = ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid);

-- Links on the catalogue listing pages: the public page reads socials and
-- custom_links, not website_url.
UPDATE products AS p SET
    socials = (
        SELECT COALESCE(jsonb_agg(s.obj ORDER BY s.ord), '[]'::jsonb)
        FROM (
            SELECT 0 AS ord, jsonb_build_object('platform', 'github', 'url', 'https://github.com/' || c.repo) AS obj
            WHERE c.repo IS NOT NULL AND c.repo <> ''
            UNION ALL
            SELECT 1, jsonb_build_object('platform', 'x', 'url', 'https://x.com/' || lower(regexp_replace(c.name, '[^a-zA-Z0-9]', '', 'g')))
        ) AS s
    ),
    custom_links = CASE
        WHEN c.website IS NULL OR c.website = '' THEN '[]'::jsonb
        ELSE jsonb_build_array(
            jsonb_build_object('label', 'Website', 'url', c.website),
            jsonb_build_object('label', 'Docs', 'url', rtrim(c.website, '/') || '/docs')
        )
    END
FROM seed_catalog c
WHERE p.id = ('10000000-0000-4000-8000-' || lpad(c.n::text, 12, '0'))::uuid;

-- ================================================================ auctions
-- Turn four catalogue listings into live auctions (asking_price_cents is the
-- starting bid). Guarded so a re-run never reopens or rewinds an auction.
UPDATE listings l SET listing_type = 'auction', asking_price_cents = a.start_cents, reserve_price_cents = a.reserve_cents,
       auction_days = a.days, ends_at = now() + a.ends_in::interval, price_confirmed_at = now() - interval '5 days'
FROM (VALUES
    (pg_temp.seed_listing_id(103), 5000000, 7500000, 7, '2 days'),    -- Bioframe: reserve not met
    (pg_temp.seed_listing_id(105), 3000000, 4500000, 5, '5 hours'),   -- Pricepeek: reserve met, ending soon
    (pg_temp.seed_listing_id(109), 1000000, 1600000, 7, '3 days'),    -- Migraguard: pre-revenue, bidding
    (pg_temp.seed_listing_id(110), 800000, 1500000, 10, '6 days')     -- Snipcap: no bids yet
) AS a (id, start_cents, reserve_cents, days, ends_in)
WHERE l.id = a.id::uuid AND l.listing_type = 'fixed_price' AND l.status = 'published' AND l.bid_count = 0;

INSERT INTO bids (listing_id, bidder_id, amount_cents, created_at)
SELECT b.listing::uuid, b.bidder::uuid, b.amount, now() - b.ago::interval
FROM (VALUES
    (pg_temp.seed_listing_id(103), '00000000-0000-4000-8000-00000000d3e3'::uuid, 5000000, '4 days'),
    (pg_temp.seed_listing_id(103), '00000000-0000-4000-8000-00000000d3e1'::uuid, 5200000, '3 days'),
    (pg_temp.seed_listing_id(103), '00000000-0000-4000-8000-00000000d3e3'::uuid, 5600000, '1 day'),
    (pg_temp.seed_listing_id(105), '00000000-0000-4000-8000-00000000d3e5'::uuid, 3000000, '4 days'),
    (pg_temp.seed_listing_id(105), '00000000-0000-4000-8000-00000000d3e1'::uuid, 3500000, '3 days'),
    (pg_temp.seed_listing_id(105), '00000000-0000-4000-8000-00000000d3e4'::uuid, 4100000, '2 days'),
    (pg_temp.seed_listing_id(105), '00000000-0000-4000-8000-00000000d3e5'::uuid, 4300000, '20 hours'),
    (pg_temp.seed_listing_id(105), '00000000-0000-4000-8000-00000000d3e4'::uuid, 4700000, '6 hours'),
    (pg_temp.seed_listing_id(109), '00000000-0000-4000-8000-00000000d3e1'::uuid, 1000000, '2 days'),
    (pg_temp.seed_listing_id(109), '00000000-0000-4000-8000-00000000d3e4'::uuid, 1150000, '1 day')
) AS b (listing, bidder, amount, ago)
WHERE NOT EXISTS (SELECT 1 FROM bids x WHERE x.listing_id = b.listing::uuid);

-- Denormalized bidding state from the bids above.
UPDATE listings l SET current_bid_cents = top.amount_cents, high_bidder_id = top.bidder_id, bid_count = top.n
FROM (
    SELECT DISTINCT ON (listing_id) listing_id, amount_cents, bidder_id, count(*) OVER (PARTITION BY listing_id) AS n
    FROM bids ORDER BY listing_id, amount_cents DESC
) AS top
WHERE l.id = top.listing_id AND l.listing_type = 'auction' AND l.status = 'published'
  AND l.id IN (pg_temp.seed_listing_id(103), pg_temp.seed_listing_id(105), pg_temp.seed_listing_id(109), pg_temp.seed_listing_id(110));

-- Priya's public profile carries a clear Checkr result so her listings show the green check.
UPDATE users SET
    first_name = 'Priya',
    last_name = 'N.',
    about = 'I build and sell small SaaS products. ShipLog and Formwell are the ones currently listed.',
    expertise = ARRAY['Full-stack engineering', 'SaaS billing', 'Product design'],
    background_check_status = 'clear'
WHERE id = '00000000-0000-4000-8000-00000000d3e0';

-- Buyer membership plans. Unsynced, so they can't be bought until an admin
-- saves them at /admin/billing/catalog with a Stripe key set.
INSERT INTO billing_products (key, name, description, kind, amount_cents, currency, interval, metadata) VALUES
    ('buyer_pro_monthly', 'Pro, monthly', 'Early access and Pro buyer tools', 'subscription', 4900, 'usd', 'month', '{"subject": "user", "grants": "buyer_pro"}'),
    ('buyer_pro_annual', 'Pro, annual', 'Early access and Pro buyer tools', 'subscription', 49000, 'usd', 'year', '{"subject": "user", "grants": "buyer_pro"}')
ON CONFLICT (key) DO NOTHING;

-- Listing plans and featured placements. Unsynced like the Pro plans above.
INSERT INTO billing_products (key, name, description, kind, amount_cents, currency, metadata) VALUES
    ('listing_plan_plus', 'Plus listing', 'Plus badge and priority in newest-first results', 'one_time', 4900, 'usd', '{"subject": "listing"}'),
    ('listing_plan_premium', 'Premium listing', 'Homepage placement and a review call', 'one_time', 29900, 'usd', '{"subject": "listing"}'),
    ('featured_7d', 'Featured for 7 days', 'Your listing in the featured strip', 'one_time', 3900, 'usd', '{"subject": "listing", "duration_days": 7}'),
    ('featured_30d', 'Featured for 30 days', 'Your listing in the featured strip', 'one_time', 11900, 'usd', '{"subject": "listing", "duration_days": 30}')
ON CONFLICT (key) DO NOTHING;

-- Listing boosts (epic 32 phase B): Product Exit runs the ad. Unsynced like the
-- rest, so they can't be bought until an admin saves them to Stripe, and
-- platform_settings.boost_enabled stays off. Prices are the founders' proposal.
INSERT INTO billing_products (key, name, description, kind, amount_cents, currency, metadata) VALUES
    ('boost_starter', 'Boost, 7 days', 'Your listing advertised on Facebook and Instagram for 7 days', 'one_time', 29900, 'usd',
     '{"subject": "listing", "grants": "boost", "duration_days": 7, "media_budget_cents": 20000, "min_reach": 8000}'),
    ('boost_growth', 'Boost, 14 days', 'Your listing advertised on Facebook and Instagram for 14 days', 'one_time', 59900, 'usd',
     '{"subject": "listing", "grants": "boost", "duration_days": 14, "media_budget_cents": 42000, "min_reach": 18000}')
ON CONFLICT (key) DO NOTHING;

-- Two promos so the featured strip has something in it, and one Plus listing.
INSERT INTO entitlements (id, user_id, product_key, subject_type, subject_id, ends_at, source)
SELECT d.id::uuid, p.owner_id, d.key, 'listing', p.id, d.ends_at, 'admin'
FROM (VALUES
    ('e0000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000003', 'featured_30d', now() + interval '30 days'),
    ('e0000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000002', 'featured_30d', now() + interval '30 days'),
    ('e0000000-0000-4000-8000-000000000003', '10000000-0000-4000-8000-000000000004', 'listing_plan_plus', NULL::timestamptz)
) AS d (id, product, key, ends_at)
JOIN products p ON p.id = d.product::uuid
ON CONFLICT (id) DO UPDATE SET ends_at = EXCLUDED.ends_at, revoked_at = NULL;

UPDATE listings SET plan = 'plus', plan_entitlement_id = 'e0000000-0000-4000-8000-000000000003'
WHERE product_id = '10000000-0000-4000-8000-000000000004' AND status = 'published'
  AND NOT EXISTS (SELECT 1 FROM listings x WHERE x.plan_entitlement_id = 'e0000000-0000-4000-8000-000000000003');

-- ---------------------------------------------------------------- past sales and reviews
-- Four completed deals (two per demo seller, two per demo buyer) with a
-- published review from each side, so profile pages show ratings. Each sale
-- is hidden from /sold (sale_visibility) so it doesn't feed public medians.
-- Ownership has already moved to the buyer, as markReleased does.
INSERT INTO products (id, owner_id, former_owner_id, name, tagline, description, category, billing_model, stage, tech_stack, started_on) VALUES
    ('10000000-0000-4000-8000-000000000021', '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e0',
     'Pingboard', 'Uptime pings with a shared team board.', '', 'developer_tools', 'subscription', 'post_revenue', '{Go,Postgres}', current_date - interval '20 months'),
    ('10000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-00000000d3e3', '00000000-0000-4000-8000-00000000d3e0',
     'Notepass', 'Shared notes for small support teams.', '', 'productivity', 'seat_based', 'post_revenue', '{TypeScript,Postgres}', current_date - interval '18 months'),
    ('10000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e2',
     'Mailglide', 'Drip email for indie apps.', '', 'marketing', 'subscription', 'post_revenue', '{Ruby,Postgres}', current_date - interval '24 months'),
    ('10000000-0000-4000-8000-000000000024', '00000000-0000-4000-8000-00000000d3e3', '00000000-0000-4000-8000-00000000d3e2',
     'Slidekit', 'Branded slide templates for founders.', '', 'media', 'usage_based', 'post_revenue', '{Svelte}', current_date - interval '15 months')
ON CONFLICT (id) DO NOTHING;

INSERT INTO listings (id, product_id, status, asking_price_cents, published_at, sale_reason, support_days, non_compete_months, price_confirmed_at) VALUES
    (pg_temp.seed_listing_id(201), '10000000-0000-4000-8000-000000000021', 'sold', 3200000, now() - interval '80 days', 'Moving on to a new project.', 30, 12, now() - interval '81 days'),
    (pg_temp.seed_listing_id(202), '10000000-0000-4000-8000-000000000022', 'sold', 1800000, now() - interval '75 days', 'Not enough time to grow it.', 30, 12, now() - interval '76 days'),
    (pg_temp.seed_listing_id(203), '10000000-0000-4000-8000-000000000023', 'sold', 2600000, now() - interval '70 days', 'Focusing on a different product.', 30, 12, now() - interval '71 days'),
    (pg_temp.seed_listing_id(204), '10000000-0000-4000-8000-000000000024', 'sold',  900000, now() - interval '65 days', 'Closing out side projects.', 14, 6, now() - interval '66 days')
ON CONFLICT (id) DO NOTHING;

INSERT INTO offers (id, listing_id, buyer_id, amount_cents, currency, message, status, created_at, decided_at) VALUES
    ('40000000-0000-4000-8000-000000000021', pg_temp.seed_listing_id(201), '00000000-0000-4000-8000-00000000d3e1', 3000000, 'USD', '', 'accepted', now() - interval '60 days', now() - interval '59 days'),
    ('40000000-0000-4000-8000-000000000022', pg_temp.seed_listing_id(202), '00000000-0000-4000-8000-00000000d3e3', 1700000, 'USD', '', 'accepted', now() - interval '58 days', now() - interval '57 days'),
    ('40000000-0000-4000-8000-000000000023', pg_temp.seed_listing_id(203), '00000000-0000-4000-8000-00000000d3e1', 2500000, 'USD', '', 'accepted', now() - interval '55 days', now() - interval '54 days'),
    ('40000000-0000-4000-8000-000000000024', pg_temp.seed_listing_id(204), '00000000-0000-4000-8000-00000000d3e3',  850000, 'USD', '', 'accepted', now() - interval '50 days', now() - interval '49 days')
ON CONFLICT (id) DO NOTHING;

INSERT INTO deals (id, listing_id, offer_id, buyer_id, seller_id, amount_cents, asking_price_cents, currency, fee_bps,
                   inspection_days, support_days, non_compete_months, status, agreements_signed_at, funded_at, completed_at,
                   created_at, sale_visibility) VALUES
    ('30000000-0000-4000-8000-000000000021', pg_temp.seed_listing_id(201), '40000000-0000-4000-8000-000000000021',
     '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e0', 3000000, 3200000, 'USD', 500,
     7, 30, 12, 'completed', now() - interval '56 days', now() - interval '55 days', now() - interval '40 days', now() - interval '59 days', 'hidden'),
    ('30000000-0000-4000-8000-000000000022', pg_temp.seed_listing_id(202), '40000000-0000-4000-8000-000000000022',
     '00000000-0000-4000-8000-00000000d3e3', '00000000-0000-4000-8000-00000000d3e0', 1700000, 1800000, 'USD', 500,
     7, 30, 12, 'completed', now() - interval '54 days', now() - interval '53 days', now() - interval '38 days', now() - interval '57 days', 'hidden'),
    ('30000000-0000-4000-8000-000000000023', pg_temp.seed_listing_id(203), '40000000-0000-4000-8000-000000000023',
     '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e2', 2500000, 2600000, 'USD', 500,
     7, 30, 12, 'completed', now() - interval '52 days', now() - interval '51 days', now() - interval '36 days', now() - interval '54 days', 'hidden'),
    ('30000000-0000-4000-8000-000000000024', pg_temp.seed_listing_id(204), '40000000-0000-4000-8000-000000000024',
     '00000000-0000-4000-8000-00000000d3e3', '00000000-0000-4000-8000-00000000d3e2', 850000, 900000, 'USD', 500,
     7, 14, 6, 'completed', now() - interval '47 days', now() - interval '46 days', now() - interval '30 days', now() - interval '49 days', 'hidden')
ON CONFLICT (id) DO NOTHING;

-- Reviewer = buyer: reviews of the seller (accuracy and handover asked).
-- Reviewer = seller: reviews of the buyer (neither asked). All published.
INSERT INTO deal_reviews (id, deal_id, reviewer_id, reviewee_id, rating, accuracy, communication, handover, body, created_at, published_at, reply_body, replied_at) VALUES
    ('50000000-0000-4000-8000-000000000001', '30000000-0000-4000-8000-000000000021', '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e0',
     5, 5, 5, 5, 'Everything in the listing matched what I received. Priya answered questions within hours and the handover checklist was complete.',
     now() - interval '35 days', now() - interval '33 days', 'Thanks Marcus, it was a pleasure working with you.', now() - interval '32 days'),
    ('50000000-0000-4000-8000-000000000002', '30000000-0000-4000-8000-000000000021', '00000000-0000-4000-8000-00000000d3e0', '00000000-0000-4000-8000-00000000d3e1',
     5, NULL, 5, NULL, 'Quick to decide, clear about what he wanted, and funded escrow right away.', now() - interval '34 days', now() - interval '33 days', '', NULL),
    ('50000000-0000-4000-8000-000000000003', '30000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-00000000d3e3', '00000000-0000-4000-8000-00000000d3e0',
     4, 4, 5, 3, 'Good communication. Revenue figures were accurate, but a couple of credentials took a few extra days to transfer.',
     now() - interval '30 days', now() - interval '28 days', '', NULL),
    ('50000000-0000-4000-8000-000000000004', '30000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-00000000d3e0', '00000000-0000-4000-8000-00000000d3e3',
     4, NULL, 4, NULL, 'Reasonable throughout. Took a little longer than expected to confirm the handover items.', now() - interval '29 days', now() - interval '28 days', '', NULL),
    ('50000000-0000-4000-8000-000000000005', '30000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-00000000d3e1', '00000000-0000-4000-8000-00000000d3e2',
     4, 3, 4, 4, 'Solid product and a smooth transfer. Churn was a bit higher than the listing suggested.',
     now() - interval '25 days', now() - interval '23 days', '', NULL),
    ('50000000-0000-4000-8000-000000000006', '30000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-00000000d3e2', '00000000-0000-4000-8000-00000000d3e1',
     5, NULL, 5, NULL, 'Professional and easy to deal with.', now() - interval '24 days', now() - interval '23 days', '', NULL),
    ('50000000-0000-4000-8000-000000000007', '30000000-0000-4000-8000-000000000024', '00000000-0000-4000-8000-00000000d3e3', '00000000-0000-4000-8000-00000000d3e2',
     5, 5, 4, 5, 'Fast and honest. Exactly as described.', now() - interval '20 days', now() - interval '18 days', '', NULL),
    ('50000000-0000-4000-8000-000000000008', '30000000-0000-4000-8000-000000000024', '00000000-0000-4000-8000-00000000d3e2', '00000000-0000-4000-8000-00000000d3e3',
     3, NULL, 3, NULL, 'Paid on time, though replies were slow and it took several nudges to finish the handover.', now() - interval '19 days', now() - interval '18 days', '', NULL)
ON CONFLICT (deal_id, reviewer_id) DO NOTHING;
