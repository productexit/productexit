# Seller target list: research (Phase 0, step 1)

**Date:** 2026-12-02 · **Goal from** `docs/GO_TO_MARKET.md`: a list of 500 sellers to contact by hand before launch.

**Status:** this is the first pass. It has **~90 named leads** from public for-sale listings and a tested method for finding the rest. It doesn't have 500 names yet. Several of the best sources (Indie Hackers posts, the r/SaaSForSale mirror, Reddit) block automated reading, so a person needs to go through them in a browser. See [Getting to 500](#5-getting-to-500).

All data below is public business information from listing pages, as shown on 2026-12-02. Revenue figures are what each page showed, which is often self-reported. Check the figures again before contacting anyone. Personal names, handles and emails are left out on purpose. Each listing URL is the way in: find the founder's own contact route from the product's website. See [Outreach rules](#4-outreach-rules).

---

## 1. Findings that change the plan

### 1.1 TrustMRR is our closest competitor, not Flippa or Acquire.com

TrustMRR (trustmrr.com, run by JustShipIt Pte. Ltd., Singapore) is a revenue-verified startup directory with a marketplace on top. It is very close to our positioning:

- Revenue is verified by connecting a payment provider. We do the same.
- Payment goes through Escrow.com. Optional NDA, then LOI, then APA. We have the same flow.
- **Fees: a flat 3% closing fee split 1.5% buyer / 1.5% seller**, plus Escrow.com's fee also split 50/50. All in, it costs 3.7% to 5.6% depending on deal size (per trustmrr.com/fees).
- Paid listing tiers are one-time: Starter $29, Growth $199, Scale $499 (per its FAQ).
- It has scale and a loud distribution channel. The directory lists ~13,700 startups (137 pages). An affiliate program pays 50% of the fee, and a well-known indie founder promotes it on X. Its X account announces each sale: acquisition #194 had happened by late 2026. One sale ($85k, January 2026) was its largest at 45 days old.
- Limits: no installments or earnouts (lump-sum escrow only), and offers are "AI-screened".

**What this means for us:**

| Topic | TrustMRR | Product Exit | Implication |
|---|---|---|---|
| Seller's fee | 1.5% + half of escrow | **1.5%** (was 5%; changed 2026-12-02, migration 075); the buyer pays Escrow.com's fee | Sellers now pay less than on TrustMRR (no share of the escrow fee). Buyers pay Escrow.com's fee but no Product Exit fee. |
| Verification | Payment provider | Stripe, Paddle, Lemon Squeezy, Plausible traffic, DNS domain, GitHub | We verify more. Lead with it. |
| Deal structures | Lump sum only | Seller notes, earnouts, share sales, LOI and exclusivity | We win on deals over $50k and on anything that isn't a clean cash sale. |
| Contracts | LOI, APA | Full agreement set, e-signature, an executed PDF per party, data room | We win on trust and on deal size. |
| Handover | Not described | Handover checklist, GitHub transfer check, revenue handover after sale | We win. |
| Audience | Large and established | None yet | Our biggest weakness. |

**Decision (2026-12-02):** the seller's success fee is now **1.5%, with no buyer fee**, to match TrustMRR's seller share (migration `075_success_fee_1_5_percent.sql`). Premium no longer lowers the fee; it keeps homepage days and the review call. With price matched, we compete on what TrustMRR doesn't do. Phase 0 outreach still aims at **$1k–$15k MRR products with something to hand over** (code, Stripe, domains, customers), where verification, structured deals and the data room matter.

### 1.2 The rest of the market, for reference

Figures are from TrustMRR's comparison pages (checked by TrustMRR on 2026-07-08, marketing copy) and from each site's own pages where noted. Treat them as rough.

| Marketplace | Seller fee | Listing fee | Notes |
|---|---|---|---|
| Acquire.com | 6–8% closing (other sources say 4–10%) | $25–100/month | ~95k visits/month; buyers pay $390–780/year |
| Flippa | 6–10% success fee | $199–1,499 packages | ~200k visits/month; general marketplace (domains, content, apps) |
| Microns.io | 10% from $1k, 8% from $10k, 6% from $100k (its pricing page) | Free | Revenue required, product ≥ 5 months old; buyers pay $40/month or $299/year |
| Empire Flippers | $10k minimum, 15% / 8%+ tiers | Free | Broker-led, larger deals |
| SideProjectors | Free basic listing, paid visibility | Free | Every listing reviewed; mostly pre-revenue code |
| r/SaaSForSale (+ saasforsale.com mirror) | None | Free | No escrow, no vetting; listings expire after 14 days on the mirror |
| ExitBid, RealMRR, IndieMaker | Various | Various | Newer, small; blogs that rank for "sell my Chrome extension" etc. |

### 1.3 What is selling, and for how much

- Most small listings on TrustMRR, Microns and SideProjectors are **AI wrappers, mobile apps and pre-revenue codebases**. Many show $0 MRR. Buyers are wary of them ("most businesses for sale are stagnating or worse": a common Indie Hackers comment).
- Real sales seen: $1.5k (6.6× ARR, 3 days), $10k (5.3× ARR, 60 days), $85k (TrustMRR's largest at the time), a pre-revenue SaaS for $800, a Chrome extension for $1,000, and a $127 MRR product for $15k.
- Benchmarks quoted for 2026 (vendor sources, rough): profitable SaaS at 3–5× annual profit; 60% of exits at 1–3× ARR. SaaS multiples compressed after a 2025 SaaS sell-off.
- Chrome extensions: $0.30–$10 per active user, depending on revenue. Buyers discount extensions that still use Manifest V2.

**What this means for supply:** a verified listing at $1k+ MRR is rare and worth chasing hard. The pre-revenue, AI-wrapper long tail is easy to get and hurts the marketplace's quality. Cap it (see [Tiers](#2-how-leads-are-tiered)).

---

## 2. How leads are tiered

| Tier | Profile | Why | Phase 0 action |
|---|---|---|---|
| **A** | $1k–$15k MRR, revenue verifiable, ≥ 12 months old | Core ICP; these sell and pay fees | Personal message + onboarding call; founding-seller Premium |
| **B** | $100–$1k MRR, or a free product with a real user base (≥ 5k users) | Good listings, smaller fees | Personal message; help with the listing |
| **C** | Pre-revenue codebases, small WordPress plugins, AI wrappers | Listing count only; hurts quality in bulk | Don't contact in Phase 0. Cap at 10% of seeded listings |
| **X** | > $30k MRR or asking > $1M | Too big for self-serve; managed-sale prospects | Keep for Phase 4 managed sales (`managed_sale_min_cents` $250k) |

---

## 3. Leads found

### 3.1 TrustMRR: listings marked for sale

Source: trustmrr.com homepage cards, the Top 100 table and `/startups` page 1 (of 137). "Revenue" on cards is not necessarily MRR. The `/acquire` page loaded empty without JavaScript.

| # | Product | What it does | Category | Revenue shown | Asking | Tier | URL |
|---|---|---|---|---|---|---|---|
| T1 | Phrase Cafe | — | Education | $731 | $18k | B | trustmrr.com/startup/phrase-cafe |
| T2 | SubmitSaaS | — | Marketing | $3.5k | $50k | A | trustmrr.com/startup/submitsaas |
| T3 | TrueSearch | — | AI | $3.1k | $145k | A | trustmrr.com/startup/truesearch |
| T4 | Era AI | — | Analytics | $4.4k | $140k | A | trustmrr.com/startup/era-ai |
| T5 | Superpower for AI | — | AI | $1.8k | $70k | A | trustmrr.com/startup/superpower-for-ai |
| T6 | Boxer AI | — | Mobile app | $3.9k | $25k | A | trustmrr.com/startup/boxer-ai |
| T7 | Private Venture (anonymous) | — | — | $4.4k | $70k | A | trustmrr.com/startup/private-venture-130 |
| T8 | Capnivo | — | Content creation | $450 | $3.5k | B | trustmrr.com/startup/capnivo |
| T9 | redmatch | — | SaaS | $143 | $1.5k | B | trustmrr.com/startup/redmatch |
| T10 | ToneSwap | — | AI | $20 | $1.2k | C | trustmrr.com/startup/toneswap |
| T11 | Aarivi | Job finder that cold-emails founders, résumé builder | — | $1.4k MRR | — | A | trustmrr.com/startup/aarivi |
| T12 | A-venture (anonymous) | AI mental-health companion for Gen Z | — | $362 MRR | — | B | trustmrr.com/startup/a-venture |
| T13 | ABHUB | No-code website builder for wineries | — | $199 MRR | — | B | trustmrr.com/startup/abhub |
| T14 | Abun.com | SEO and growth toolkit | — | $102 MRR | — | B | trustmrr.com/startup/abun-com |
| T15 | 90 Days Challenge | Habit tracker app | — | $18 MRR | — | C | trustmrr.com/startup/90-days-challenge |
| T16 | 3-extension Chrome bundle | 3 Chrome extensions, 12k+ weekly users | — | $0 | — | B (users) | trustmrr.com/startup/20-000-weekly-users-15-000-tier-1-country-users-no-maintenance-browser-extension |
| T17 | Chrome extension, 60k weekly users | 3 years old, never monetised (also on Flippa) | — | $0 | — | B (users) | trustmrr.com/startup/60-000-weekly-users-40-000-daily-users-chrome-extension-3-years-old-no-maintenance |
| T18 | 1UI | AI design canvas, Figma alternative | — | $0 | — | C | trustmrr.com/startup/1uidev |
| T19 | 2ndopinion | Multi-model AI code review | — | $0 | — | C | trustmrr.com/startup/2ndopinion |
| T20 | 240fps | Screenshots to device mockups | — | $0 | — | C | trustmrr.com/startup/240fps |
| T21 | 5UGC | AI UGC video ads | — | $0 | — | C | trustmrr.com/startup/5ugc-ai-ugc-video |
| T22 | Ace It | AI exam prep | — | $0 | — | C | trustmrr.com/startup/ace-it |
| T23 | 3 Pixel Grid | Animated 3×3 indicator patterns | — | $0 | — | C | trustmrr.com/startup/3-pixel-grid |
| T24 | 2048 Classic | Number puzzle game | — | $0 | — | C | trustmrr.com/startup/2048-classic-number-puzzle |

Out of profile (tier X, managed-sale prospects later): Polifly ($2M ask), JAYMAKER AI ($300k), Vsub ($500k), two confidential listings at $500k, AbMaxx ($25k MRR), and the Top-100 "for sale" entries at $40k–$330k MRR (1Lookup, PROSP, Livity, Boothie, Project A, Speel.co, Vid.AI, Conductor, White Glove Content, Nutria, Laper, DirectRoles, and three confidential ones). Treat that "for sale" tag on large companies with care: some may be inbound-offer toggles, not real sales.

### 3.2 Microns.io

Source: microns.io homepage (14 live listings). Revenue is TTM or annual, not MRR.

| # | Listing | What it does | Revenue (yr) | Asking | Tier | URL |
|---|---|---|---|---|---|---|
| M1 | Chat API & SDKs platform | Chat API and SDKs for products | $78.4k | $200k | A | microns.io/startup-listings/chat-api-sdks-platform |
| M2 | Apify data-extraction actors | 180 pay-per-event Apify actors | $31k | $89k | A | microns.io/startup-listings/apify-data-extraction-actors |
| M3 | AI video creator iOS app | TikTok Shop affiliate videos | $12.5k | $50k | A | microns.io/startup-listings/ai-video-creator-ios-app-for-tiktok-shop-affiliates |
| M4 | E-commerce profit tracker | P&L SaaS for online stores | $11.6k | $16k | A | microns.io/startup-listings/e-commerce-profit-tracker |
| M5 | AI video generator iOS app | AI video app | $7.2k | $15k | B | microns.io/startup-listings/ai-video-generator-ios-app |
| M6 | Star Wars board-game companion | App for the X-Wing game (IP risk) | $4.1k | $10k | B | microns.io/startup-listings/star-wars-board-game-app |
| M7 | AI writing assistant | Writing tool for small businesses | $2.3k | $5.5k | B | microns.io/startup-listings/ai-writing-assistant |
| M8 | AI book summaries | Summarise and chat with books | $1.1k | $3.6k | B | microns.io/startup-listings/ai-powered-book-summaries |
| M9 | AI résumé checker | Résumé tailoring | $864 | $10k | B | microns.io/startup-listings/ai-resume-checker-and-writer |
| M10 | Forex backtesting simulator | Bar-by-bar replay for traders | $783 | $14.9k | B | microns.io/startup-listings/forex-backtesting-trading-simulator |
| M11 | AI coding agent and chat | Beginner app builder | $390 | $27k | C | microns.io/startup-listings/ai-coding-agent-and-chat |
| M12 | IT certification exam platform | Practice exams | $44 | $1k | C | microns.io/startup-listings/exam-platform-for-it-certifications |
| M13 | AI agent marketplace | Support-bot marketplace | $45 | $14.5k | C | microns.io/startup-listings/ai-agent-marketplace |
| M14 | Sustainable-living site + WP plugin | Content site + affiliate plugin | $180 | $1.5k | C (not software-first) | microns.io/startup-listings/sustainable-living-website-wordpress-affiliate-plugin |

### 3.3 Flippa (software listings under $100k, found by search)

| # | Listing | Shown | Tier | URL |
|---|---|---|---|---|
| F1 | 13-year-old micro-SaaS bridging WordPress form builders and SMB CRMs | Asking $90.6k, $3.8k/month profit, 992 subscribers, "data verified", Stripe | A | flippa.com/13555723 |
| F2 | Former $43k MRR SaaS, now ~$10k MRR, being revived since Aug 2026 | Asking ~$37k (check), "vetted + data verified" | A | flippa.com/13434962 |
| F3 | AI captioning SaaS, $5.5k MRR, 3 years old, organic | Reduced to $110k | A | flippa.com/12923207 |
| F4 | Chrome extension, 10.5k active users, ~$361/month profit | — | B | flippa.com/12085118 |
| F5 | Chrome + Edge extension bundle, 60k users, pre-revenue | — | B | flippa.com/12630918 |

### 3.4 SideProjectors

Source: sideprojectors.com SaaS and Browser category pages. The extracted pages show no prices or revenue, and almost all are pre-revenue. **All tier C**: ActiPanel (appointments SaaS), Cadence (habit OS, pre-revenue), AEGIS (AI agent platform), MediCore (clinic management), OpsMind AI, Table Grabber (Chrome MV3 table exporter), XReply (AI replies for X), Copilots (LinkedIn + Upwork extensions), Helper Developer (browser automation), LockeDex (game companion), Commerce Brief (blog). Not worth Phase 0 time. Revisit for listing count after launch.

### 3.5 WordPress.org "adopt-me" plugins

Source: wordpress.org/plugins/tags/adopt-me/ (17 plugins). Authors who tag a plugin "adopt-me" want a new owner, but most want to *give* it away, not sell it, and installs are small. Only two have meaningful installs:

| # | Plugin | Installs | URL |
|---|---|---|---|
| W1 | Share on Mastodon | 1,000+ | wordpress.org/plugins/share-on-mastodon/ |
| W2 | WP REST Yoast Meta | 1,000+ | wordpress.org/plugins/wp-rest-yoast-meta/ |

The rest (Include Mastodon Feed 800+, Custom Query Blocks 700+, Divi Title Module 200+, and 12 under 100) are tier C. **Conclusion:** the adopt-me tag isn't a source of paying sellers. Paid plugins with a free version on wordpress.org are a better WordPress source (see 5.2).

### 3.6 Indie Hackers posts

Indie Hackers returns HTTP 403 to automated reads, so these come from search snippets only and need a person to open them:

| # | Post | Signal | URL |
|---|---|---|---|
| I1 | "Thinking of selling my side project" | Static hosting app, 1,200+ signups, $0 revenue, asks where to list | indiehackers.com/post/thinking-of-selling-my-side-project-10f94c7df5 |
| I2 | "Where can I sell a SaaS business profiting $1500/mo?" | $1.7k MRR, $1.5k profit: **tier A** | indiehackers.com/post/where-can-i-sell-a-saas-business-profiting-1500-mo-32163192a9 |
| I3 | "I'm selling my SaaS … for $3000" | PostPro AI, creator tool | indiehackers.com/post/i-m-selling-my-saas-and-it-s-built-for-the-creator-gold-rush-for-3000-but-genius-idea-36034bbd14 |
| I4 | "48 hours after posting my failed SaaS" | Got 3 offers of $500–1,200 | indiehackers.com/post/48-hours-after-posting-my-failed-saas-what-i-learned-about-selling-code-92Y8hiDjejMdqnJCrlff |

**Buyers found while searching** (for the Phase 1 buyer list, not this file): a buyer looking for $5–10k MRR with up to $300k (indiehackers.com/post/looking-to-acquire-a-saas-5k-to-10k-mrr-da941d9c76), and Noosa Labs, a serial acquirer targeting $200–600k ARR at 50%+ margins.

### 3.7 Summary

| Source | Leads | Tier A | Tier B | Tier C | Tier X |
|---|---|---|---|---|---|
| TrustMRR | 24 + 21 out of profile | 7 | 7 | 10 | 21 |
| Microns | 14 | 4 | 6 | 4 | 0 |
| Flippa | 5 | 3 | 2 | 0 | 0 |
| SideProjectors | 11 | 0 | 0 | 11 | 0 |
| WordPress adopt-me | 17 | 0 | 2 | 15 | 0 |
| Indie Hackers | 4 | 1 | 1 | 2 | 0 |
| **Total** | **96** | **15** | **18** | **42** | **21** |

Fifteen tier-A leads from public marketplaces is thin, and every one of them is already listed somewhere else. **Most of the 500 have to come from founders who aren't listed anywhere yet** (section 5).

---

## 4. Outreach rules

These apply to every lead in this file and to the CRM it becomes.

1. **Never solicit through a competitor's messaging system.** TrustMRR, Microns, Flippa and Acquire.com route contact through their platform, and using it to pull sellers away almost certainly breaks their terms and burns our name in a small community. Contact the founder through **their own product's** public channels: the site's contact page, support address, or the founder's public social profile linked from the product.
2. **Lead with something useful, not "move your listing".** For already-listed sellers: a free valuation, a second channel (listing on Product Exit doesn't stop them listing elsewhere, and we don't require exclusivity), and the things they don't get there (seller notes, earnouts, data room, handover checks).
3. **One message and one follow-up.** Templates are in `docs/GO_TO_MARKET.md` Appendix A.
4. **Keep the CRM private.** It holds names and contact routes for real people. Don't commit it to this repo. Keep it in a private sheet with access limited to whoever does outreach, record the source of each contact (where we found the address, for GDPR and CAN-SPAM), and delete anyone who asks to be removed.
5. **Check before you write.** Re-read the listing. If it sold or was withdrawn, skip it.

---

## 5. Getting to 500

Public for-sale listings give ~100 leads, mostly small. The other ~400 come from founders who might sell but haven't said so. These need a person working in a browser, about 2–3 minutes a lead. Ranked by expected tier-A yield:

### 5.1 Revenue directories, not for-sale pages (target: 150 leads)

TrustMRR's full directory (~13,700 startups), Open Startups, Baremetrics Open Startups, Scrappy Startups and SaaSBoard show verified revenue for products that **aren't** for sale. Filter for:

- $1k–$15k MRR
- flat or falling for 6+ months (stalled growth is the strongest signal of a future sale)
- the founder has started something new (check their profile)

These founders already trust "connect Stripe to prove revenue", so our verification pitch lands.

### 5.2 App stores and plugin directories (target: 100 leads)

- **Chrome Web Store:** extensions with 5k+ users, a paid tier, ratings ≥ 4, and no update in 12+ months, or still on Manifest V2 (owners facing a rewrite are motivated to sell).
- **WordPress.org:** plugins with 10k+ installs that also sell a Pro version, not updated in 12+ months.
- **Shopify App Store, Atlassian Marketplace, Figma community, Zapier/Make integrations:** small paid apps with reviews and a stale changelog.
- Product Hunt launches from 2022–2024 with a live paid plan and a quiet founder.

### 5.3 Founder signals on social and forums (target: 100 leads)

Search weekly on X, Indie Hackers, Reddit (r/SaaS, r/microsaas, r/SideProject, r/SaaSForSale, r/EntrepreneurRideAlong) and Hacker News for phrases such as:

- "thinking of selling", "should I sell", "open to offers", "acquisition offer", "what is my SaaS worth"
- "lost motivation", "burned out on", "shutting down", "sunsetting", "moving on from", "new full-time job"
- "looking for someone to take over"

A sunsetting notice is the best signal of all: offer the sale as an alternative to shutting down.

### 5.4 Earlier marketplace listings (target: 50 leads)

Listings on Acquire, Flippa and Microns that were withdrawn or expired without a sale (search results and archived listing titles). The founder still wants out and was let down by the last channel. Contact them through their own product, never the marketplace.

### 5.5 Our own network (target: 50 leads)

Every founder the team knows, their founder friends, and anyone who has asked us "how would I sell this?". These convert best.

### Weekly cadence to fill it

| Week | Work | Running total |
|---|---|---|
| 1 | Tier A and B from this file (33) + network (50) | ~85 |
| 2 | Revenue directories (150) | ~235 |
| 3 | App stores and plugins (100) | ~335 |
| 4 | Social and forum signals (100) + old listings (50) | ~485 |
| ongoing | Social signals, weekly | 500+ |

The CRM needs these columns: product, URL, source, tier, revenue (as shown) and date seen, signal (why we think they'd sell), contact route (where, not the address itself, if it's shared), message date, follow-up date, reply, call booked, listed (y/n), notes.

---

## 6. Open questions for you

1. ~~Fee vs. TrustMRR.~~ Decided: 1.5%, seller-paid, no buyer fee.
2. **Do we accept sellers who are listed elsewhere?** Recommended: yes, no exclusivity (we don't enforce any today). Mention it in the pitch.
3. **Tier C cap.** Is 10% of seeded listings the right ceiling for pre-revenue and AI-wrapper products?
4. **Who works the list?** About 20 hours of browser research to reach 500, then ~5 hours a week.

---

## Sources

- TrustMRR: [home](https://trustmrr.com), [fees](https://trustmrr.com/fees), [compare](https://trustmrr.com/compare), [vs Acquire](https://trustmrr.com/compare/trustmrr-vs-acquire), [vs Flippa](https://trustmrr.com/compare/trustmrr-vs-flippa), [vs Microns](https://trustmrr.com/compare/trustmrr-vs-microns), [vs Empire Flippers](https://trustmrr.com/compare/trustmrr-vs-empire-flippers), [FAQ](https://trustmrr.com/faq), [why sell](https://trustmrr.com/why-sell-on-trustmrr), [startups directory](https://trustmrr.com/startups)
- TrustMRR sale announcements on X: [$85k sale](https://x.com/marclou/status/2016892441237082209), [$800 sale](https://x.com/marclou/status/2046932801455526285), [acquisition #137](https://x.com/trust_mrr/status/2080538193024417959), [acquisition #194](https://x.com/trust_mrr/status/2111493350545404385), [listing example](https://x.com/trust_mrr/status/2104900388117967312)
- Microns: [home](https://www.microns.io/), [pricing](https://www.microns.io/pricing), [sell](https://www.microns.io/sell-your-startup)
- [SideProjectors](https://www.sideprojectors.com/)
- WordPress: [adopt-me tag](https://wordpress.org/plugins/tags/adopt-me/), [taking over a plugin](https://developer.wordpress.org/plugins/wordpress-org/take-over-an-existing-plugin/)
- Flippa listings: [13555723](https://flippa.com/13555723), [13434962](https://flippa.com/13434962), [12923207](https://flippa.com/12923207), [12085118](https://flippa.com/12085118), [12630918](https://flippa.com/12630918)
- Indie Hackers posts: listed in 3.6, plus [Noosa Labs](https://www.indiehackers.com/post/tech/acquiring-micro-saas-products-and-growing-them-to-120k-mrr-uC42WHXCFk9lKt3HTPK0)
- Market roundups (vendor-written, rough): [Superframeworks](https://superframeworks.com/articles/best-places-sell-startup-microsaas), [RealMRR](https://realmrr.app/blog/where-to-sell-micro-saas-2026-acquire-trustmrr-flippa-realmrr), [Startupa.ge](https://startupa.ge/blog/best-startup-marketplaces-buy-sell-saas), [ExitBid on Chrome extensions](https://exitbid.io/blog/how-much-is-a-chrome-extension-worth-2026), [MakerStack on OpenStartup](https://makerstack.co/reviews/openstartup-review/), [SaaStr on the 2025 sell-off](https://www.saastr.com/page/32/)
- Not readable by automated fetch (needs a browser): Indie Hackers posts (403), [saasforsale.com](https://saasforsale.com/) (JavaScript-only), Reddit threads.
