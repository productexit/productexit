# Go-to-market plan

**Date:** 2026-12-02 · **Assumes:** Product Exit is deployed, the launch blockers in `docs/launch.md` are closed (counsel-approved legal text and agreements, production on Cloudflare, Escrow.com and Stripe live), and the billing catalog is synced to Stripe.

This plan covers how we get the first buyers and sellers, how we reach them, what we say, and how we know it's working. Prices and fees below are the values in the catalog and `platform_settings` today. Change them in the admin portal, not in this document, and update this file when they move.

---

## 1. The problem we solve, and for whom

A marketplace is two cold-start problems at once. Sellers won't list where there are no buyers, and buyers won't browse where there are no listings. **Supply comes first**: a buyer who finds 15 good, verified listings comes back, but a seller who lists into an empty room leaves. The whole plan is ordered around that.

### Positioning

> **The marketplace for software and SaaS, built by engineers.** Verified revenue, verified traffic, verified code, and a deal flow that runs from first message to escrow release in one place.

What sets us apart from Flippa (big, noisy, low trust) and Acquire.com (curated, closed to small deals, subscription-heavy for buyers):

| What buyers and sellers worry about | What Product Exit does about it | Where it lives |
|---|---|---|
| "Are the numbers real?" | Read-only revenue connectors (Stripe, Paddle, Lemon Squeezy, Dodo Payments), Plausible traffic, DNS domain check, GitHub repo stats. Each is a visible badge. | Studio sources, `ListingDetail` |
| "Will I get scammed on payment?" | Escrow.com holds the money; we never touch funds. Identity (Stripe Identity) and background checks (Checkr). | Deal room, escrow |
| "The legal side is scary." | Built-in NDA, LOI, purchase, IP and transition agreements with e-signature and an executed PDF for each party. | Deal room |
| "How do I hand over the code, Stripe, the domain?" | Handover checklist, GitHub transfer check, revenue handover after sale. | Deal room, guides |
| "What's it worth?" | Free valuation tool, real sold multiples by category. | `/valuation`, `/sold` |
| "Listing costs a lot." | Listing is **free**. We earn when the deal closes. | Fees page |

**One-line pitch for sellers:** *List your software product free, prove your numbers in two clicks, and sell through escrow. You pay 1.5% only when it sells.*

**One-line pitch for buyers:** *Browse verified software businesses with real revenue data, make offers, and close through escrow with the contracts already written.*

### Who we go after first (ideal customer profiles)

Sell to the narrowest group that can make the marketplace feel full, then widen.

**Sellers (priority order)**

1. **Indie hackers and solo SaaS founders, $500–$15k MRR.** Large in number, online in public (X, Indie Hackers, Reddit, Hacker News), already use Stripe, and badly served: too small for brokers, wary of Flippa. This is the core segment.
2. **Developers with side projects, browser extensions, apps and APIs**, pre-revenue to $500 MRR. High volume, lower value. Good for listing count and SEO, not for revenue. Our positioning copy explicitly includes them.
3. **Small agencies and studios** sitting on products they built and stopped growing. Each can list several.
4. **Micro-PE and holding-company portfolio sellers** pruning assets. Few, but they bring several listings and repeat.

**Buyers (priority order)**

1. **Individual operators** ("acquisition entrepreneurs") with $10k–$500k to deploy who want a business instead of a startup. They read the same blogs and podcasts as sellers.
2. **Indie founders buying a second or third product** to bolt onto an existing audience.
3. **Micro-PE funds and holding companies** buying several assets a year. They're the Pro membership and team-seats customers.
4. **Strategic buyers**: SaaS companies buying a competitor or a feature.

### Business model, and what each channel is worth

| Revenue line | Price today | Notes |
|---|---|---|
| Success fee | 1.5% of sale price (`success_fee_bps` 150), seller pays; no buyer fee | Set on 2026-12-02 to match the seller's share on TrustMRR (migration 075, `docs/go-to-market/sellers.md`). Escrow.com's fee is paid by the buyer (`escrow_fee_payer`). |
| Plus listing | $49 one-time | Badge, ranks first in newest-first, weekly digest priority |
| Premium listing | $299 one-time | Homepage days and a review call. No fee discount since the base fee fell to 1.5% |
| Featured | $39 / 7 days, $119 / 30 days | Featured strip, never reorders search |
| Valuation report | $149 | Frozen report with comps |
| Assisted due diligence | $499 | Reviewer checks the data room |
| Managed sale | Custom fee, deals ≥ $250k | Broker-assisted |
| Pro buyer | $49/month or $490/year | Early access (48 h), instant alerts, full MRR history, CSV, team seats |

**Unit economics to aim for:** at a typical small-SaaS deal of $40k, the 1.5% success fee is $600. If 1 in 4 serious listings sells within 6 months, a seller is worth about **$150 in expected fees**, plus plans and add-ons (Plus $49, Premium $299, featuring, the valuation report). That number sets how much we can spend to acquire a listing: **up to $30–$50 per qualified listing** in the first year. At this fee, paid plans, featuring and Pro buyer memberships carry as much of the revenue as success fees do, so selling them is part of the plan, not a bonus. Volume matters more than before: the low fee is the reason a seller picks us, and we earn it back on the number of deals.

---

## 2. Launch phases

| Phase | When | Goal | Exit criteria |
|---|---|---|---|
| **0. Seed supply** | 6 weeks before public launch | 40–60 real listings, at least half with a revenue connector | 40 published listings, 20 verified-revenue |
| **1. Private beta** | Launch −4 weeks → launch | 300–500 buyers on the waitlist and digest, the first offers | 25 offers made, 3 deals in escrow |
| **2. Public launch** | Launch week | Attention spike and a backlog of signups | 1,000 signups, 100 listings in 2 weeks |
| **3. Repeatable engine** | Months 2–6 | Channels that work every week without the founders pushing | 30+ new listings/month, 10+ closed deals/month by month 6 |
| **4. Expand** | Months 6–12 | Larger deals, more buyer types, partnerships | Managed sales, fund buyers, partner referrals |

### Phase 0: seed supply by hand (weeks −6 to −2)

Nothing in this phase scales, on purpose.

1. **Build a target list of 500 sellers.** Sources:
   - Indie Hackers products with public revenue, and founders posting "thinking of selling" or "lost motivation" threads.
   - Public revenue dashboards (Open Startup pages, the "build in public" crowd on X posting MRR screenshots).
   - Chrome Web Store, WordPress plugin directory, Shopify app store, Product Hunt: products with reviews but no updates in 12+ months (a sign the founder has moved on).
   - Microconf, Indie Hackers and r/SaaS posts asking "how do I sell my SaaS?".
   - Expired or stalled listings on other marketplaces (contact the founder directly, never scrape private data).
   - Our own network: every founder we know.
2. **Personal outreach** (templates in [Appendix A](#appendix-a-outreach-templates)). One message per person, mentioning their product by name. No sequences of five follow-ups: one message, one follow-up after 5 days.
3. **White-glove onboarding.** For each yes, a 20-minute call where we help them connect Stripe, verify the domain, write the listing and pick a price with the valuation tool. Use the "New Listing" autofill from their website to save time.
4. **Founding seller offer:** free Premium plan (homepage days, review call, valuation report) for the first 50 sellers who publish with a verified revenue source. Grant it as an admin entitlement (`/admin/billing/entitlements`, audited). It costs no cash (about $15k of list price) and buys the thing we need most: credible, verified supply.
5. **Turn on early access from day one.** Listings get the 48-hour Pro window, which gives the Pro plan something real to sell at launch.

**Quality bar for seeded listings:** real product, owner verified by email and DNS, a revenue or traffic connector or a clear pre-revenue label, at least 3 gallery images. Ten great listings beat 100 thin ones. Turn on `listing_review_mode = first_listing` so every new seller's first listing is reviewed by us.

### Phase 1: private beta and buyer waitlist (weeks −4 to 0)

1. **Waitlist landing page** with the newsletter signup (`/newsletter`, double opt-in already built). Promise: "The weekly list of verified software businesses for sale, every Monday."
2. **Send the weekly digest from week −3** even if it has only 10 listings. It builds the habit and the list. Plus and Premium listings rank first in it.
3. **Invite 100 known buyers** by hand: operators, micro-PE, people who've bought on other marketplaces, members of acquisition communities. Ask each to create a buyer profile with `open_to_invitations` on, so matchmaking can invite them to new listings.
4. **Push for the first deals.** Personally introduce good buyer profiles to matching sellers (the matchmaking card shows sellers counts; we can nudge buyers). The first three deals through escrow are the launch story: we need them done end to end before we talk publicly.
5. **Collect testimonials and case studies.** Success stories need both parties' consent (`case_study_*_consent_at`); ask at completion.

### Phase 2: public launch week

Run everything in the same 5 days so it compounds.

| Day | Action |
|---|---|
| Mon | Product Hunt launch (category: SaaS / Developer Tools). Founders in the comments all day. |
| Mon | Launch post on X and LinkedIn from each founder: the story of why we built it, with the first deal as proof. |
| Tue | "Show HN: Product Exit, a marketplace for selling software with verified revenue". Lead with the engineering: read-only Stripe Connect, DNS verification, GitHub transfer checks, executed PDFs. HN likes the how. |
| Tue | Indie Hackers launch post and milestone. |
| Wed | Reddit: r/SaaS, r/indiehackers, r/microsaas, r/EntrepreneurRideAlong. Value-first posts (see [Community](#community)), never a bare link. |
| Thu | Newsletter sponsorships go out (booked 3 weeks before). |
| Fri | Publish "Launch week by the numbers": listings, verified revenue on the platform, offers made. Transparency is a marketing channel for this audience. |

Launch-week offer: **free Plus plan for any listing published during launch week** with a verified revenue source.

---

## 3. Channels: how we reach people

Channels are ranked by expected return for us. Spend time in this order.

### 3.1 SEO and content (the long-term engine)

Already built: server-rendered meta for every listing, category pages (`/c/<category>`), sold pages (`/sold`), profile pages, guides (`server/content/guides`), the sitemap and OG images.

**Content plan.** One guide a week, each aimed at a search with buying or selling intent. The dated list is `docs/go-to-market/agents/guide-plan.md`; these are the clusters it draws on:

| Cluster | Example articles | Who it reaches |
|---|---|---|
| Selling | "How to sell a SaaS business", "How much is my SaaS worth?", "Selling a Chrome extension", "Selling a WordPress plugin", "Selling a Shopify app", "Asset sale vs share sale" (exists) | Sellers |
| Valuation | "SaaS valuation multiples in 2027", "ARR vs MRR multiples", "How churn changes your valuation" | Sellers, linked to `/valuation` |
| Buying | "How to buy a SaaS business", "Due diligence checklist", "Questions to ask a seller", "Financing a micro-SaaS acquisition" | Buyers |
| Handover | "Transferring Stripe, domains and GitHub" (exists), "Moving a Stripe account to a new owner", "Transferring an App Store app" | Both, and trust |
| Data | Quarterly "Small software M&A report" from our own sold data (once a category has 5+ sales, medians are public) | Press, backlinks |

**Programmatic pages** we already have and should promote: category pages with intros (`PUT /admin/categories/{slug}`; write an intro for each before launch), sold-multiple pages per category, and the public profile pages with track records.

**Free tools are the best links.** The valuation calculator is the lead magnet: it captures email (`valuation_leads`, with marketing consent) and pre-fills a listing through signup. Promote it everywhere. Candidates for the next free tools: an MRR/churn calculator that reads a CSV, a "sale readiness" checklist, an NDA template download.

**Target:** organic search is 30%+ of new signups by month 9.

### 3.2 Founder-led social (fastest early channel)

Our sellers live on X, LinkedIn and Indie Hackers. Each founder posts 4–5 times a week:

- Weekly "new on Product Exit" thread: 3–5 interesting listings, figures shown only if the NDA allows (the anonymous view, never more).
- Deal stories, with consent: "a $6k MRR helpdesk add-on sold in 23 days at 3.1× ARR".
- Build-in-public about the platform: numbers, what we shipped, what went wrong.
- Short teardown threads: "what makes a listing sell", "why buyers walked away", using aggregate data.

Reply generously to "should I sell?" and "how do I value my SaaS?" posts. Link to the guide or calculator, not to the sign-up page.

### 3.3 Community

Show up where both sides gather, with a rule: **give 10 times before asking once**.

- **Indie Hackers, r/SaaS, r/microsaas, r/indiehackers, r/Entrepreneur:** answer valuation and selling questions; post the quarterly data report.
- **Hacker News:** Show HN at launch; later, engineering write-ups (how we verify revenue read-only, how escrow mirroring works). Never ask for upvotes.
- **Slack and Discord groups:** Microconf, Indie Worldwide, SaaS founder groups, acquisition-entrepreneur communities. Join as people, not as a brand.
- **Our own community, later (month 4+):** a buyer-and-seller office hours call each month: live listing teardowns, Q&A with someone who sold.

### 3.4 Direct outreach (supply)

Keep running the Phase 0 motion after launch as a weekly habit: **50 hand-picked, personal messages a week** to founders whose products show signs of a likely sale (stalled updates, a "lost motivation" post, a founder who's started a new company). Track it in a simple CRM (a sheet is fine at first): name, product, source, date, reply, listed (y/n).

Expected funnel per 100 messages: 20–30 replies, 8–12 calls, 4–6 listings. That's 10–15 new listings a month from one person spending 5 hours a week.

Also reach out to **buyers** directly: people who post "looking to acquire a SaaS" on X or LinkedIn, and searchers in acquisition communities. Invite them to set up a buyer profile and saved searches.

### 3.5 Partnerships

| Partner | What they get | What we get |
|---|---|---|
| **Business brokers too busy for small deals** | Referral share on deals they send us (use the referral program: 20% of our fee, `referral_reward_bps`; at a 1.5% fee that's 0.3% of the price, so consider raising it for partners) | Sub-$100k deals they'd turn down |
| **Fractional CFOs, bookkeepers for SaaS** (e.g. firms that do SaaS accounting) | A referral share; a quality-of-books story for their clients | Pre-diligenced sellers |
| **M&A lawyers who do small deals** | Introductions to deal parties who need counsel | Trust, and a referral path for buyers who want a lawyer |
| **Acquisition-financing lenders (SBA lenders, revenue-based financing)** | Deal flow of financeable businesses | Buyers who can actually close bigger deals |
| **Dev-tool and SaaS-tool companies** (billing, hosting, analytics) | Content partnerships, "how to sell a business built on X" | Their customer lists via co-marketing |
| **Podcasts and newsletters about acquisitions and indie business** | Sponsorship or a data segment each quarter | Buyer and seller reach |

Start with 3 partners, measure, then add. A partner who sends nothing in 90 days gets dropped.

### 3.6 Email and lifecycle (retention, already built)

We have the tools; the job is to write good copy and watch the numbers.

| Email / feature | Goal | Metric to watch |
|---|---|---|
| Weekly digest (Mondays) | Bring buyers back every week | Open rate > 40%, click rate > 8% |
| Saved-search alerts (instant for Pro, daily/weekly otherwise) | Buyers see matching listings first | Alert → listing view |
| Watchlist updates, auction reminders | Turn interest into offers | Watch → offer conversion |
| Listing weekly report (sellers) | Keep sellers engaged and show traffic | Sellers who act on a tip |
| Matchmaking invitations | Push good listings to qualified buyers | Invite → NDA or message |
| Valuation report email | Convert calculator users to sellers | Lead → listing within 90 days |

**Write onboarding nudges** for the gaps (copy changes, not new features): a seller who signs up but hasn't connected a revenue source after 3 days; a buyer with no saved search after 1 day. (Built: one reminder about a draft left unfinished for 5 days, `draft_reminder`.)

### 3.7 Paid acquisition (small and measured)

Don't spend on paid ads until organic and outreach work, so we have a conversion baseline. From month 2:

- **Newsletter sponsorships** first: the best ROI for this audience. Indie-business, SaaS and acquisition newsletters. Budget $1–3k/month. Each gets its own `?ref=` link so listing analytics and signups attribute it.
- **Search ads** on exact high-intent seller terms ("sell my saas", "sell chrome extension", "saas valuation"). Cap at $1,500/month until cost per published listing is under $150.
- **Retargeting** of valuation-calculator users only. Note: Plausible is cookieless and we only set the refresh cookie and `ref`. **Adding an ad pixel needs a real consent banner first** (see AGENTS.md, Legal documents: cookies). Decide with counsel before turning on any pixel.
- **No paid social to buyers** early: cheap clicks, poor buyers.

### 3.8 Referrals (built)

Every user has a referral link (`/r/{code}`). A referrer earns 20% of our success fee when a referred seller completes a sale (KYC-verified sellers only, 14-day hold, W-9 over $600/year). Referred listings also get a free featured week.

Promote it to: sellers who just closed a deal (they know other founders), partners (above), and active buyers. Put the link in the post-sale email and the success-story page. Counsel must settle the 1099 question first (`docs/launch.md` L-5). The link sets no cookie: the code travels in the signup URL and the tab's `sessionStorage` (L-7).

### 3.9 PR

Not a launch channel for us; a credibility channel later. Pitch the **quarterly data report** (median multiples by category, time to sell, what verified revenue does to price) to tech and small-business reporters and newsletters. Data gets covered; launches mostly don't.

---

## 4. Funnels and conversion

### Seller funnel

```
Visit (guide / valuation / social)  →  Valuation or signup
  → Draft listing (autofill from website)
  → Connect revenue source + verify domain
  → Publish (free, or Plus / Premium)
  → First message / NDA / offer
  → Deal opened → Escrow funded → Completed
```

| Step | Target conversion | Lever |
|---|---|---|
| Valuation user → signup | 15% | Pre-filled listing, "get your report" |
| Signup → draft | 60% | Autofill, onboarding |
| Draft → published | 50% | Readiness checklist, 3-day nudge, onboarding call for > $5k MRR |
| Published → first offer (60 days) | 40% | Pricing within the suggested range, verified badges, matchmaking |
| Offer → completed deal | 35% | LOI, contracts, escrow, deal-room support |

**Pricing is the biggest lever on sell-through.** The Studio already warns when the price is above the valuation range. In onboarding calls, push sellers toward the range; overpriced listings sit, and a marketplace full of stale listings scares buyers off.

### Buyer funnel

```
Visit (digest / SEO / social)  →  Browse  →  Signup + buyer profile
  → Saved search / watch  →  NDA / message  →  Offer  →  Deal
```

Buyers who complete a profile (with proof of funds) get matchmaking invitations, and sellers trust their offers more. Push profile completion in onboarding.

---

## 5. Trust and safety as marketing

Trust is our product. Say it in the open:

- A public **"How we verify"** page: what each badge means, what it doesn't, and the fact that connectors are read-only.
- A public **"How escrow works"** guide (exists): we never hold money.
- **Show the fraud work:** shill-bid detection, suspensions, NDA masking. Write about it in plain terms.
- **Never inflate numbers.** Marketplace stats on the homepage (listings, verified MRR listed, deals closed) must be real and from the database.
- Quick, human support for the first 6 months: any message answered the same business day.

---

## 6. Metrics and targets

### North star

**Gross merchandise value (GMV) of completed deals per month.** It moves only when both sides work.

### Weekly dashboard

| Area | Metric | Month 1 | Month 3 | Month 6 | Month 12 |
|---|---|---|---|---|---|
| Supply | New published listings | 60 | 40 | 60 | 100 |
| Supply | Share with verified revenue | 50% | 50% | 55% | 60% |
| Supply | Live listings | 100 | 150 | 250 | 450 |
| Demand | New buyer signups | 800 | 500 | 800 | 1,500 |
| Demand | Digest subscribers (total) | 1,500 | 3,000 | 6,000 | 15,000 |
| Liquidity | Listings with ≥ 1 offer in 60 days | 25% | 35% | 40% | 45% |
| Liquidity | Median days to first offer | — | 21 | 14 | 10 |
| Deals | Deals completed | 3 | 6 | 12 | 25 |
| Revenue | GMV completed | $100k | $250k | $500k | $1.2M |
| Revenue | Success fees + plans + add-ons + Pro | $3k | $9k | $19k | $45k |
| Revenue | Pro members | 20 | 60 | 150 | 400 |

These are targets for planning, not forecasts. Revisit them at the end of month 2 with real data.

**Liquidity matters more than size.** If listings with an offer within 60 days falls below 25%, stop buying supply and spend on demand (buyer outreach, digest, newsletters) until it recovers. If buyers complain there's nothing to buy, do the opposite.

### Where the numbers come from

- Signups, listings, offers, deals, GMV: the admin portal and the database.
- Traffic and sources: Plausible (`VITE_PLAUSIBLE_DOMAIN`) and listing analytics (`?ref=`, `?src=email`).
- Email: outbox delivery data and suppression counts (`/admin/emails`).
- Paid channels: tag every link with `ref` or a UTM, and track cost per published listing and per completed deal.

---

## 7. Team, budget and cadence

### Who does what (founders, first 6 months)

| Role | Time | Owns |
|---|---|---|
| Founder A: supply | ~60% | Seller outreach, onboarding calls, partnerships, deal support |
| Founder B: demand and content | ~60% | Guides, social, digest copy, community, buyer outreach |
| Both | ~40% | Product fixes driven by what users say, support, trust and safety |

First hire (month 4–6, once deals are steady): a **deal manager**, part supply, part deal-room support. They also run managed sales (≥ $250k).

### Budget (first 6 months)

| Item | Monthly | Notes |
|---|---|---|
| Newsletter sponsorships | $1,500–3,000 | From month 2, measure each one |
| Search ads | $0–1,500 | From month 3, only if CAC < $150 per listing |
| Founding-seller Premium plans | $0 cash (~$15k list price) | Premium for the first 50 |
| Tools (CRM, scheduling, design) | $200 | |
| Product Hunt / launch assets | $500 one-off | |
| **Total cash** | **~$2–5k/month** | |

### Cadence

- **Weekly (Monday):** dashboard review, 30 minutes. Pick the one funnel step to improve this week.
- **Weekly:** 50 seller messages, 2 content pieces, 1 digest, 1 "new listings" thread.
- **Monthly:** channel review: keep, double down or kill each channel by cost per published listing and per completed deal.
- **Quarterly:** data report, pricing review (fee, plans, Pro), plan update in this file.

---

## 8. Risks and how we handle them

| Risk | Sign | Response |
|---|---|---|
| Empty marketplace at launch | < 40 listings at launch date | Delay public launch; keep doing Phase 0. A late launch costs less than a dead one. |
| Low-quality or fraudulent listings hurt trust | Reports, flags, chargebacks on plans | Keep `listing_review_mode` on; suspend fast (runbook); publish what we removed. |
| Sellers overprice, listings go stale | Low offer rate, high price vs. suggested range | Price coaching on calls; "price check" email to listings with 0 offers after 30 days. |
| Buyers ghost after NDA | NDAs signed, few offers | Proof-of-funds badges, matchmaking only to complete profiles, seller response-time coaching. |
| Deals stall in legal | Deals stuck in `awaiting_signatures` | Counsel-approved templates are a launch blocker (L-3); deal-room support from a person. |
| Competitors match us on verification | Flippa/Acquire launch similar connectors | Compete on price (free listing, 1.5% only on success, no buyer fee), small-deal focus, and the full deal flow in one place. |
| Founders burn out on manual outreach | Outreach drops below 30/week | Hire the deal manager earlier; automate research (lists), never the message. |
| Regulatory questions (brokering, referral payouts) | Counsel memo (L-5) not done | No referral payouts or managed-sale fees until counsel signs off. |

---

## 9. First 30 days after launch: checklist

- [ ] 50 seller messages sent every week, tracked
- [ ] Every new listing reviewed and, for > $5k MRR, an onboarding call offered
- [ ] Digest sent every Monday; open and click rates recorded
- [ ] 8 new guides or articles published
- [ ] Intro text written for every category page
- [ ] Valuation calculator promoted in every guide
- [ ] Three newsletter sponsorships booked and measured
- [ ] Three partners signed (one broker, one bookkeeper, one lender)
- [ ] First three success stories published (with both parties' consent)
- [ ] "How we verify" page live
- [ ] Month-1 metrics reviewed; targets for months 2–3 adjusted

---

## Appendix A: outreach templates

Always personalise the first line. Never send these unedited, and never send more than one follow-up.

**Seller, cold (X DM / email)**

> Hi {name}, I've been following {product} since {specific thing: launch post, MRR update}. Not sure if you've thought about selling, but if you ever do: we built Product Exit, a marketplace just for software products. Listing is free, you connect Stripe read-only so buyers trust the numbers, and the deal runs through Escrow.com with contracts included. 1.5% only if it sells, and no fee for the buyer.
>
> Happy to run a free valuation for {product} either way. Worth a look?

**Seller, "thinking of selling" post**

> Saw your post about maybe selling {product}. Rough guide: small SaaS has been trading around {category median}× ARR on our sold page ({link}), though churn and growth move it a lot. Our free calculator gives a range in a minute: {valuation link}. Happy to answer anything, no pitch.

**Seller, follow-up (day 5)**

> Quick follow-up in case this got buried. If now isn't the time, no problem. I'll stop here.

**Buyer, "looking to acquire" post**

> Saw you're looking to buy a SaaS. We run Product Exit: every listing can show revenue pulled read-only from Stripe/Paddle/Lemon Squeezy, and deals close through Escrow.com. Set a saved search and you'll get matches as they're published: {link}. What size and category are you after?

**Partner (broker / bookkeeper)**

> Hi {name}, we run Product Exit, a marketplace for software businesses with verified revenue and escrow built in. Brokers often turn down deals under $100k; we're built for them. If you send us a client who sells, you get a share of our fee. Open to a 15-minute call?

## Appendix B: launch assets to prepare

- [ ] Product Hunt page: tagline, 5 screenshots (listing with badges, Studio sources, deal room, valuation, sold page), 60-second video
- [ ] Show HN post draft (engineering angle)
- [ ] Founders' launch posts (X, LinkedIn)
- [ ] Press kit page: logo, screenshots, one-paragraph description, founder bios
- [ ] OG images checked for homepage, `/valuation`, `/sold`, categories
- [ ] Demo listing tour (video, 3 minutes) for onboarding calls
- [ ] FAQ: fees, escrow, verification, NDA, what happens after the sale
