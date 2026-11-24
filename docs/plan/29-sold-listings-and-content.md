# 29 · Sold listings and content pages

**Priority:** P3 · **Size:** M · **Depends on:** 07

## Goal

Public proof that deals close on Product Exit (a "Recently sold" feed with multiples). Content that ranks in search and educates first-time sellers. These pages are the SEO engine.

## Stories

### 29.1 Recently sold

*As a visitor, I want to see what has sold and for how much.*

**Acceptance criteria**
- When a deal completes, the seller is asked: "Show this sale publicly?" The options are:
  - full (name and price)
  - anonymous (category and multiple only)
  - hidden
  
  The default is anonymous. A listing with an NDA identity mask can only be anonymous or hidden.
- `/sold` lists sold listings: category, business model, MRR band, sale price (or band), multiple of annual revenue, time to sell, and verified badges.
- Aggregates per category: median multiple, median days to sell. These feed the valuation model (epic 16) once there are 5 or more sales per category.
- Sold pages are indexable (epic 07) with `noindex` when hidden.

### 29.2 Guides and blog

*As a first-time seller, I want to learn how to sell my SaaS.*

**Acceptance criteria**
- Markdown content in the repo (`content/guides/*.md`, with frontmatter: title, description, date, author, tags), rendered at `/guides/<slug>` with the existing markdown renderer. This avoids a CMS.
- Each guide page has title, description and OG tags (epic 07) and JSON-LD `Article`, and is listed in the sitemap.
- Starter set:
  - How to value a SaaS business
  - Preparing for due diligence
  - Asset sale vs. share sale
  - How escrow works on Product Exit
  - Transferring Stripe, domains and GitHub
  - Writing a listing that sells
- Guides link to the valuation tool and "List your SaaS".

### 29.3 Success stories

**Acceptance criteria**
- With both parties' consent, an admin can publish a case study about a completed deal: quotes, the timeline from the deal events, and the multiple. It's stored as content and linked from `/sold`.

## Out of scope

- Comments on guides, and author accounts.
